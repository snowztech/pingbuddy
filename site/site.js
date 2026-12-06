// A copy button on each code block that doesn't have one.
for (const pre of document.querySelectorAll(".sn-prose pre, .part pre:not(.command)")) {
  if (pre.closest(".sn-code")) continue;
  const button = Object.assign(document.createElement("button"), { className: "sn-copy-btn copy" });
  button.dataset.snCopy = pre.textContent.trim();
  button.setAttribute("aria-label", "Copy");
  pre.append(button);
}

// Sections fade up once as they scroll in.
const seen = new IntersectionObserver(entries => {
  for (const e of entries) if (e.isIntersecting) { e.target.classList.add("in"); seen.unobserve(e.target); }
}, { rootMargin: "0px 0px -10% 0px" });
document.querySelectorAll(".reveal").forEach(el => seen.observe(el));
