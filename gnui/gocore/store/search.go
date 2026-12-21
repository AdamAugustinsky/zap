package store

import (
	"slices"
	"strings"
)

// How many of a word's occurrences make it rare, and common, and how many of
// the newest messages are looked through for common ones. Variables for the
// tests.
var (
	searchRare   = 1_000
	searchCommon = 20_000
	searchWindow = 2_000
)

// searchKeys is the query (column r) and its arguments for the rowids of the
// newest limit messages with a word starting with each of words, in scope.
//
// The words are indexed by (token,chat,id), which says nothing of time, so
// something has to put the matches in order. Reading each match's row for its
// time costs a page a match: a search's first letter matches most of an
// archive, 2.9 s at 200,000 messages (19 s from a cold disk) with the archive
// locked. Three ways are cheap, each for words of its own kind, and counting
// a word's occurrences up to searchCommon takes 0.4 ms:
//
//   - a rare word: read its matches' rows;
//   - common words: look at the words of the newest messages, which nearly
//     always hold a page of hits;
//   - else, and when those did not: walk the index of times, newest first,
//     and look each message up in the sets of matches.
func (s *Archive) searchKeys(words []string, chat string, start, end int64, starred bool, limit int) (string, []any, error) {
	scope, scopeArgs := "1", []any{}
	index := " INDEXED BY messages_recent"
	if chat != "" {
		scope, scopeArgs = scope+" AND m.chat=?", append(scopeArgs, chat)
		index = " INDEXED BY messages_page"
	}
	if start > 0 {
		scope, scopeArgs = scope+" AND m.ts>=?", append(scopeArgs, start)
	}
	if end > 0 {
		scope, scopeArgs = scope+" AND m.ts<?", append(scopeArgs, end)
	}
	shown := " AND NOT EXISTS(SELECT 1 FROM chat_visibility v WHERE v.chat=m.chat AND v.locked<>0)"
	if starred {
		shown += " AND EXISTS(SELECT 1 FROM message_flags f WHERE f.chat=m.chat AND f.id=m.id AND f.starred=1)"
	}
	const order = " ORDER BY m.ts DESC,m.ord DESC,m.id DESC LIMIT ?"
	if len(words) == 0 {
		return "SELECT m.rowid r FROM messages m WHERE " + scope + shown + order, append(scopeArgs, limit), nil
	}

	type counted struct {
		word string
		n    int
	}
	found := make([]counted, len(words))
	for i, word := range words {
		found[i].word = word
		if err := s.db.QueryRow("SELECT count(*) FROM (SELECT 1 FROM tokens WHERE token>=? AND token<? LIMIT ?)", word, wordEnd(word), searchCommon).Scan(&found[i].n); err != nil {
			return "", nil, err
		}
	}
	slices.SortStableFunc(found, func(a, b counted) int { return a.n - b.n })

	// A message's own words, and the set of a word's messages.
	const has = " AND EXISTS(SELECT 1 FROM tokens t INDEXED BY tokens_message WHERE t.chat=m.chat AND t.id=m.id AND t.token>=? AND t.token<?)"
	in, inArgs := " AND (m.chat,m.id) IN (SELECT chat,id FROM tokens WHERE token>=? AND token<?)", []any{}
	if chat != "" {
		in, inArgs = " AND (m.chat,m.id) IN (SELECT chat,id FROM tokens WHERE token>=? AND token<? AND chat=?)", append(inArgs, chat)
	}
	hasAll := func(args []any, words []counted) []any {
		for _, w := range words {
			args = append(args, w.word, wordEnd(w.word))
		}
		return args
	}

	rarest := found[0]
	if rarest.n < searchRare {
		args := append(slices.Clone(scopeArgs), rarest.word, wordEnd(rarest.word))
		args = hasAll(append(args, inArgs...), found[1:])
		return "SELECT m.rowid r FROM messages m WHERE " + scope + in + strings.Repeat(has, len(found)-1) + shown + order, append(args, limit), nil
	}
	if rarest.n >= searchCommon {
		q := "SELECT m.rowid r FROM (SELECT rowid,chat,id,ts,ord FROM messages m" + index + " WHERE " + scope + order + ") m WHERE 1" + strings.Repeat(has, len(found)) + shown + order
		args := append(hasAll(append(slices.Clone(scopeArgs), searchWindow), found), limit)
		var n int
		if err := s.db.QueryRow("SELECT count(*) FROM ("+q+")", args...).Scan(&n); err != nil || n == limit {
			return q, args, err
		}
	}
	q, args := "SELECT m.rowid r FROM messages m"+index+" WHERE "+scope, slices.Clone(scopeArgs)
	for _, w := range found {
		q += in
		args = append(append(args, w.word, wordEnd(w.word)), inArgs...)
	}
	return q + shown + order, append(args, limit), nil
}

// wordEnd is past every token that starts with word.
func wordEnd(word string) string { return word + "\U0010ffff" }
