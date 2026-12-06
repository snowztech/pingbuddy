// Draws each .strip as 90 days, oldest first. data-days lists the bad ones,
// like "61d 62w": day 61 down, day 62 with a short outage.
for (const strip of document.querySelectorAll(".strip")) {
  const marks = Object.fromEntries((strip.dataset.days || "").split(" ").filter(Boolean).map(m => [+m.slice(0, -1), m.at(-1)]));
  strip.setAttribute("aria-hidden", "true");
  for (let day = 0; day < 90; day++) {
    const bar = strip.appendChild(document.createElement("i"));
    if (marks[day] === "d") bar.className = "down";
    if (marks[day] === "w") bar.className = "warn";
  }
}
