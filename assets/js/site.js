// Theme switcher and header menu. theme-bootstrap.html sets the first theme
// before paint; this keeps it in sync with the controls, storage and the OS.

const root = document.documentElement
const media = matchMedia("(prefers-color-scheme: dark)")

function storedPreference() {
  try {
    const stored = localStorage.getItem("theme")
    return stored === "light" || stored === "dark" ? stored : "system"
  } catch {
    return "system"
  }
}

function writePreference(preference) {
  try {
    localStorage.setItem("theme", preference)
  } catch {}
}

function initThemeSwitcher() {
  const themeMeta = document.querySelector('meta[name="theme-color"][data-theme-color]')
  const schemeMeta = document.querySelector('meta[name="color-scheme"]')
  const buttons = [...document.querySelectorAll("[data-theme-set]")]
  const flip = document.querySelector("[data-theme-flip]")

  const resolvedTheme = (preference) =>
    preference === "dark" || (preference === "system" && media.matches) ? "dark" : "light"

  function applyTheme(preference, persist) {
    const theme = resolvedTheme(preference)
    const changed = root.dataset.theme !== theme
    if (changed) root.dataset.theme = theme
    if (root.dataset.themePreference !== preference)
      root.dataset.themePreference = preference
    if (persist) writePreference(preference)

    const scheme = preference === "system" ? "light dark" : preference
    if (schemeMeta && schemeMeta.content !== scheme) schemeMeta.content = scheme
    const color = theme === "dark" ? "#1a2230" : "#f8f9fb"
    if (themeMeta && themeMeta.content !== color) themeMeta.content = color

    for (const button of buttons) {
      const active = button.dataset.themeSet === preference
      button.setAttribute("aria-checked", String(active))
      button.tabIndex = active ? 0 : -1
    }
    flip?.setAttribute("aria-pressed", String(theme === "dark"))
    if (changed) document.dispatchEvent(new CustomEvent("site:theme-change"))
  }

  const keys = ["ArrowLeft", "ArrowUp", "ArrowRight", "ArrowDown", "Home", "End"]
  for (const button of buttons) {
    button.addEventListener("click", () => applyTheme(button.dataset.themeSet, true))
    button.addEventListener("keydown", (event) => {
      if (!keys.includes(event.key)) return
      event.preventDefault()

      const last = buttons.length - 1
      let index = buttons.indexOf(button)
      if (event.key === "Home") index = 0
      else if (event.key === "End") index = last
      else if (event.key === "ArrowLeft" || event.key === "ArrowUp")
        index = index === 0 ? last : index - 1
      else index = index === last ? 0 : index + 1

      buttons[index].focus()
      applyTheme(buttons[index].dataset.themeSet, true)
    })
  }

  flip?.addEventListener("click", () =>
    document.dispatchEvent(new CustomEvent("site:toggle-theme"))
  )
  document.addEventListener("site:toggle-theme", () =>
    applyTheme(root.dataset.theme === "dark" ? "light" : "dark", true)
  )
  media.addEventListener("change", () => {
    if ((root.dataset.themePreference || storedPreference()) === "system")
      applyTheme("system", false)
  })
  addEventListener("storage", (event) => {
    if (event.key === "theme" || event.key === null) applyTheme(storedPreference(), false)
  })

  applyTheme(storedPreference(), false)
}

function initNavigation() {
  const wrapper = document.querySelector("[data-nav]")
  const toggle = document.querySelector("[data-nav-toggle]")
  const menu = document.querySelector("[data-nav-menu]")
  if (!wrapper || !toggle || !menu) return

  let hideTimer
  const isOpen = () => toggle.getAttribute("aria-expanded") === "true"

  function onKey(event) {
    if (event.key !== "Escape") return
    close()
    toggle.focus()
  }

  function onOutside(event) {
    if (!wrapper.contains(event.target)) close()
  }

  function open() {
    clearTimeout(hideTimer)
    if (isOpen()) return

    menu.hidden = false
    toggle.setAttribute("aria-expanded", "true")
    requestAnimationFrame(() => {
      if (isOpen()) menu.classList.add("is-open")
    })
    document.addEventListener("keydown", onKey)
    document.addEventListener("click", onOutside, true)
  }

  function close() {
    if (!isOpen()) return

    menu.classList.remove("is-open")
    toggle.setAttribute("aria-expanded", "false")
    document.removeEventListener("keydown", onKey)
    document.removeEventListener("click", onOutside, true)

    // Hide once the fade ends, or after 250ms if no transition runs.
    const hide = (event) => {
      if (event && (event.target !== menu || event.propertyName !== "opacity")) return
      clearTimeout(hideTimer)
      menu.removeEventListener("transitionend", hide)
      if (!isOpen()) menu.hidden = true
    }
    menu.addEventListener("transitionend", hide)
    hideTimer = setTimeout(hide, 250)
  }

  toggle.addEventListener("click", () => (isOpen() ? close() : open()))
}

initThemeSwitcher()
initNavigation()
