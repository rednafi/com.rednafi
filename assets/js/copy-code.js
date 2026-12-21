// Copy buttons for code blocks. The page carries the button in a template, so
// pages without copyable code load neither the markup nor this script.

const status = document.querySelector("[data-copy-status]")
const template = document.querySelector("[data-copy-code-template]")
const labels = new WeakMap()
const timers = new WeakMap()

if (template) {
  for (const block of document.querySelectorAll(".codeblock[data-copyable]")) {
    if (block.querySelector(".copy-code") || !block.querySelector("code")) continue
    const language = (block.dataset.lang || "").trim().toLowerCase()
    const button = template.content.firstElementChild.cloneNode(true)
    button.setAttribute(
      "aria-label",
      `Copy ${language ? `${language} ` : ""}code to clipboard`
    )
    block.prepend(button)
  }

  document.addEventListener("click", async (event) => {
    const button = event.target.closest?.(".copy-code")
    const code = button?.closest(".codeblock")?.querySelector("code")
    if (!code) return
    // innerText adds a break after each block-level .line span, doubling
    // every newline; textContent holds the code exactly.
    const text = code.textContent.replace(/\n$/, "")
    try {
      await navigator.clipboard.writeText(text)
    } catch {
      return
    }
    flash(button)
  })
}

function flash(button) {
  if (!labels.has(button)) labels.set(button, button.getAttribute("aria-label"))
  button.classList.add("copied")
  button.setAttribute("aria-label", "Copied to clipboard")
  if (status) status.textContent = "Copied to clipboard"

  clearTimeout(timers.get(button))
  timers.set(
    button,
    setTimeout(() => {
      button.classList.remove("copied")
      button.setAttribute("aria-label", labels.get(button))
      if (status) status.textContent = ""
    }, 2000)
  )
}
