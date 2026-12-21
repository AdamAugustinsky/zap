//go:build darwin

package speech

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"

	"zapfast/internal/testbin"
)

// The Speech framework through the Objective-C runtime: an SFSpeechRecognizer
// for the system's language, answering on a queue of its own (never the
// main thread, which this call may be blocking), and an
// SFSpeechURLRecognitionRequest over a WAVE file that must stay on the
// device.

const (
	pathSpeech = "/System/Library/Frameworks/Speech.framework/Speech"
	pathObjC   = "/usr/lib/libobjc.A.dylib"

	// SFSpeechRecognizerAuthorizationStatus
	authNotDetermined = 0
	authDenied        = 1
	authRestricted    = 2
	authAuthorized    = 3
)

var sp struct {
	once sync.Once
	err  error

	integer   func(id objc.ID, sel objc.SEL) int64
	boolean   func(id objc.ID, sel objc.SEL) bool
	setBool   func(id objc.ID, sel objc.SEL, v bool)
	sendStr   func(id objc.ID, sel objc.SEL, s *byte) objc.ID
	sendBlock func(id objc.ID, sel objc.SEL, b objc.Block)
	sendTask  func(id objc.ID, sel objc.SEL, req objc.ID, b objc.Block) objc.ID
	utf8      func(id objc.ID, sel objc.SEL) *byte
	responds  func(id objc.ID, sel objc.SEL, s objc.SEL) bool

	clsRecognizer, clsRequest, clsURL, clsString, clsQueue objc.ID

	alloc, init, release, authStatus, askAuth, available, onDevice, setQueue objc.SEL
	withUTF8, fileURL, initWithURL, setOnDevice, setPartial, setPunct        objc.SEL
	task, isFinal, best, formatted, describe, utf8Sel, cancel                objc.SEL
}

func load() error {
	sp.once.Do(func() {
		if _, err := purego.Dlopen(pathSpeech, purego.RTLD_LAZY|purego.RTLD_GLOBAL); err != nil {
			sp.err = err
			return
		}
		o, err := purego.Dlopen(pathObjC, purego.RTLD_LAZY|purego.RTLD_GLOBAL)
		if err != nil {
			sp.err = err
			return
		}
		send, err := purego.Dlsym(o, "objc_msgSend")
		if err != nil {
			sp.err = err
			return
		}
		for _, dst := range []any{&sp.integer, &sp.boolean, &sp.setBool, &sp.sendStr, &sp.sendBlock, &sp.sendTask, &sp.utf8, &sp.responds} {
			purego.RegisterFunc(dst, send)
		}
		sp.clsRecognizer = objc.ID(objc.GetClass("SFSpeechRecognizer"))
		sp.clsRequest = objc.ID(objc.GetClass("SFSpeechURLRecognitionRequest"))
		sp.clsURL = objc.ID(objc.GetClass("NSURL"))
		sp.clsString = objc.ID(objc.GetClass("NSString"))
		sp.clsQueue = objc.ID(objc.GetClass("NSOperationQueue"))
		if sp.clsRecognizer == 0 || sp.clsRequest == 0 {
			sp.err = fmt.Errorf("the Speech framework's recognizer is missing")
			return
		}
		r := objc.RegisterName
		sp.alloc, sp.init, sp.release = r("alloc"), r("init"), r("release")
		sp.authStatus, sp.askAuth = r("authorizationStatus"), r("requestAuthorization:")
		sp.available, sp.onDevice, sp.setQueue = r("isAvailable"), r("supportsOnDeviceRecognition"), r("setQueue:")
		sp.withUTF8, sp.fileURL, sp.initWithURL = r("stringWithUTF8String:"), r("fileURLWithPath:"), r("initWithURL:")
		sp.setOnDevice, sp.setPartial = r("setRequiresOnDeviceRecognition:"), r("setShouldReportPartialResults:")
		sp.setPunct = r("setAddsPunctuation:")
		sp.task, sp.isFinal = r("recognitionTaskWithRequest:resultHandler:"), r("isFinal")
		sp.best, sp.formatted = r("bestTranscription"), r("formattedString")
		sp.describe, sp.utf8Sel, sp.cancel = r("localizedDescription"), r("UTF8String"), r("cancel")
	})
	if sp.err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, sp.err)
	}
	return nil
}

// authorize is the person's answer, asking them the first time.
func authorize() error {
	st := sp.integer(sp.clsRecognizer, sp.authStatus)
	if st == authNotDetermined {
		done := make(chan int64, 1)
		var block objc.Block
		block = objc.NewBlock(func(_ objc.Block, status int64) {
			done <- status
		})
		sp.sendBlock(sp.clsRecognizer, sp.askAuth, block)
		st = <-done
		go block.Release()
	}
	switch st {
	case authAuthorized:
		return nil
	case authDenied, authRestricted:
		return ErrDenied
	}
	return ErrDenied
}

func transcribeFile(path string, seconds float64, lang string) (string, error) {
	if testbin.Is() && os.Getenv("ZAP_LIVE_SPEECH") == "" {
		return "", ErrUnavailable // a test never asks the system unless told to
	}
	if err := load(); err != nil {
		return "", err
	}
	if err := authorize(); err != nil {
		return "", err
	}
	rec, err := recognizer(lang)
	if err != nil {
		return "", err
	}

	p := append([]byte(path), 0)
	url := sp.clsURL.Send(sp.fileURL, sp.sendStr(sp.clsString, sp.withUTF8, &p[0]))
	if url == 0 {
		return "", fmt.Errorf("speech: no URL for the note")
	}
	req := sp.clsRequest.Send(sp.alloc).Send(sp.initWithURL, url)
	if req == 0 {
		return "", fmt.Errorf("speech: no request for the note")
	}
	defer req.Send(sp.release)
	sp.setBool(req, sp.setOnDevice, true)
	sp.setBool(req, sp.setPartial, false)
	if sp.responds(req, objc.RegisterName("respondsToSelector:"), sp.setPunct) {
		sp.setBool(req, sp.setPunct, true)
	}

	type answer struct {
		text string
		err  error
	}
	done := make(chan answer, 1)
	var block objc.Block
	block = objc.NewBlock(func(_ objc.Block, result, errObj objc.ID) {
		switch {
		case result != 0 && sp.boolean(result, sp.isFinal):
			t := result.Send(sp.best)
			text := ""
			if t != 0 {
				text = str(t.Send(sp.formatted))
			}
			if text == "" {
				done <- answer{err: ErrNoSpeech}
			} else {
				done <- answer{text: text}
			}
		case errObj != 0:
			msg := str(errObj.Send(sp.describe))
			if msg == "" {
				msg = "the recognition failed"
			}
			// "No speech detected" is an error to the framework
			done <- answer{err: fmt.Errorf("%w (%s)", ErrNoSpeech, msg)}
		}
	})
	task := sp.sendTask(rec, sp.task, req, block)
	var a answer
	select {
	case a = <-done:
	case <-time.After(30*time.Second + time.Duration(seconds*2*float64(time.Second))):
		if task != 0 {
			task.Send(sp.cancel)
		}
		a.err = fmt.Errorf("speech: no transcript after waiting")
	}
	go block.Release()
	return a.text, a.err
}

// recognizers are kept per language: making one loads its model, which
// takes seconds.
var recognizers struct {
	mu sync.Mutex
	by map[string]objc.ID
}

// recognizer is lang's recognizer ("" the system's), on a queue of its own.
// The locale is named: the process's current locale follows the app's own
// localization (English), not the person's language.
func recognizer(lang string) (objc.ID, error) {
	recognizers.mu.Lock()
	defer recognizers.mu.Unlock()
	if r, ok := recognizers.by[lang]; ok {
		return r, nil
	}
	rec := sp.clsRecognizer.Send(sp.alloc)
	if lang != "" {
		id := append([]byte(strings.ReplaceAll(lang, "-", "_")), 0)
		loc := objc.ID(objc.GetClass("NSLocale")).Send(objc.RegisterName("localeWithLocaleIdentifier:"), sp.sendStr(sp.clsString, sp.withUTF8, &id[0]))
		rec = rec.Send(objc.RegisterName("initWithLocale:"), loc)
	} else {
		rec = rec.Send(sp.init)
	}
	if rec == 0 || !sp.boolean(rec, sp.onDevice) {
		return 0, ErrNoOnDevice
	}
	if !sp.boolean(rec, sp.available) {
		return 0, ErrUnavailable
	}
	rec.Send(sp.setQueue, sp.clsQueue.Send(sp.alloc).Send(sp.init))
	if recognizers.by == nil {
		recognizers.by = map[string]objc.ID{}
	}
	recognizers.by[lang] = rec // kept for the process
	return rec, nil
}

// str is an NSString's text.
func str(s objc.ID) string {
	if s == 0 {
		return ""
	}
	p := sp.utf8(s, sp.utf8Sel)
	if p == nil {
		return ""
	}
	n := 0
	for *(*byte)(unsafe.Add(unsafe.Pointer(p), n)) != 0 {
		n++
	}
	return string(unsafe.Slice(p, n))
}
