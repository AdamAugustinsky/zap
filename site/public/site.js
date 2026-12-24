// The hero's light and dark halves follow the slider laid over them.
const split = document.querySelector(".split");
split.querySelector("input").addEventListener("input", (e) => {
  split.classList.add("moved"); // ends the opening animation
  split.style.setProperty("--p", e.target.value / 100);
});

// A link to a closed answer opens it.
function openTarget() {
  const target = location.hash && document.getElementById(location.hash.slice(1));
  if (target instanceof HTMLDetailsElement) target.open = true;
}
addEventListener("hashchange", openTarget);
openTarget();

const note = document.querySelector("[data-req]");
const downloads = document.querySelectorAll("[data-download]");
// iPads call themselves Macs; no Mac has a touch screen.
const onMac = /Mac/.test(navigator.platform) && navigator.maxTouchPoints < 2;

for (const link of downloads) {
  if (onMac) {
    link.addEventListener("click", () => {
      note.textContent = "Downloading. Next, open Zap.dmg and drag Zap to Applications.";
    });
    continue;
  }
  // A disk image is no use here: offer the page's link to take to the Mac.
  if (!navigator.share && !navigator.clipboard) continue;
  const label = navigator.share ? "Send to your Mac" : "Copy link for your Mac";
  link.textContent = "short" in link.dataset ? "Get Zap" : label;
  link.addEventListener("click", async (e) => {
    e.preventDefault();
    const url = "https://zap.a3lab.ai/";
    try {
      if (navigator.share) {
        await navigator.share({ title: "Zap for Mac", url });
      } else {
        await navigator.clipboard.writeText(url);
        link.textContent = "Link copied";
        setTimeout(() => { link.textContent = "short" in link.dataset ? "Get Zap" : label; }, 2000);
      }
    } catch (err) {
      if (err.name !== "AbortError") location.href = link.href; // AbortError: the share sheet was closed
    }
  });
}
if (!onMac) note.textContent = "Zap runs on Macs with Apple silicon and macOS 14 or later.";
