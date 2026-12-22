// Command palette: quick links from the page template, full-text search from
// Pagefind (loaded on first query), and two-key shortcuts such as "g h".

const dialog = document.querySelector("[data-command-palette]")
const triggers = document.querySelectorAll("[data-command-open]")
const input = dialog?.querySelector("[data-command-input]")
const results = dialog?.querySelector("[data-command-results]")
const label = dialog?.querySelector("[data-command-group-label]")
const empty = dialog?.querySelector("[data-command-empty]")
const status = dialog?.querySelector("[data-command-status]")
const template = dialog?.querySelector("[data-command-quick-links]")

if (triggers.length && input && results && label && empty && status && template)
  initPalette()

function initPalette() {
  const quickLinks = [...template.content.querySelectorAll("[data-title]")].map((link) => ({
    title: link.dataset.title || "",
    description: link.dataset.description || "",
    keywords: link.dataset.keywords || "",
    shortcut: link.dataset.commandShortcut || "",
    action: link.dataset.commandAction || "",
    url: link.getAttribute("href") || "/"
  }))
  const quick = (links) => links.map((link) => ({ data: link, source: "quick-link" }))

  // shortcuts[first key][second key] is a URL or the "theme" action.
  const shortcuts = {}
  for (const link of quickLinks) {
    const keys = link.shortcut.split(/\s+/)
    if (keys.length !== 2) continue
    shortcuts[keys[0]] ??= {}
    shortcuts[keys[0]][keys[1]] = link.action || link.url
  }

  let pagefind
  let timer
  let sequence = 0
  let active = -1
  let lastFocus
  let chord = ""
  let chordTimer

  const normalized = (value) =>
    String(value || "")
      .toLowerCase()
      .normalize("NFD")
      .replace(/[\u0300-\u036f]/g, "")

  function normalizedURL(value) {
    try {
      const url = new URL(value, location.origin)
      return url.pathname.replace(/index\.html$/, "") + url.hash
    } catch {
      return value
    }
  }

  // The names section-label.html shows elsewhere.
  const sections = {
    ai: "AI",
    go: "Go",
    javascript: "JavaScript",
    misc: "Misc",
    python: "Python",
    shards: "Shards",
    system: "System",
    typescript: "TypeScript",
    zephyr: "Zephyr"
  }
  const sectionName = (value) =>
    sections[normalizedURL(value).split("/").find(Boolean)] || "Page"

  function resultNode(item, source, index) {
    const link = document.createElement(item.action ? "button" : "a")
    if (item.action) {
      link.type = "button"
      link.dataset.commandAction = item.action
      link.addEventListener("click", () => {
        document.dispatchEvent(new CustomEvent("site:toggle-theme"))
        closePalette()
      })
    } else {
      link.href = item.url
    }
    link.id = `command-palette-result-${index}`
    link.dataset.commandResult = ""
    link.dataset.commandSource = source
    link.setAttribute("role", "option")
    link.setAttribute("aria-selected", "false")
    link.tabIndex = -1

    const copy = document.createElement("span")
    copy.className = "command-palette__result-copy"
    const title = document.createElement("strong")
    title.textContent = item.meta?.title || item.title || "Untitled"
    const excerpt = document.createElement("small")
    excerpt.textContent = item.plain_excerpt || item.description || "Open this result"
    copy.append(title, excerpt)

    const kind = document.createElement("span")
    kind.className = "command-palette__result-meta"
    if (source === "quick-link" && item.shortcut) {
      kind.classList.add("command-palette__shortcut")
      for (const key of item.shortcut.split(/\s+/)) {
        const keycap = document.createElement("kbd")
        keycap.textContent = key.toUpperCase()
        kind.append(keycap)
      }
    } else {
      kind.textContent = sectionName(item.url)
    }

    link.append(copy, kind)
    return link
  }

  const options = () => [...results.querySelectorAll("[data-command-result]")]

  function setActive(index, scroll) {
    const items = options()
    if (!items.length) {
      active = -1
      input.removeAttribute("aria-activedescendant")
      return
    }
    active = (index + items.length) % items.length
    items.forEach((item, position) => {
      const selected = position === active
      item.classList.toggle("is-active", selected)
      item.setAttribute("aria-selected", String(selected))
    })
    input.setAttribute("aria-activedescendant", items[active].id)
    if (scroll) items[active].scrollIntoView({ block: "nearest" })
  }

  function render(items, heading, loading) {
    results.replaceChildren(
      ...items.slice(0, 8).map((item, index) => resultNode(item.data, item.source, index))
    )
    label.textContent = heading
    label.hidden = !items.length && !loading
    empty.hidden = loading || !!items.length
    results.setAttribute("aria-busy", String(!!loading))
    setActive(items.length ? 0 : -1, false)
  }

  function showQuickLinks() {
    render(quick(quickLinks), "Navigate", false)
    status.textContent = `${quickLinks.length} navigation links`
  }

  function search(query) {
    clearTimeout(timer)
    const request = ++sequence
    if (!query) {
      showQuickLinks()
      return
    }

    const words = normalized(query).split(/\s+/).filter(Boolean)
    const matches = quickLinks.filter((link) => {
      const haystack = normalized([link.title, link.description, link.keywords].join(" "))
      return words.every((word) => haystack.includes(word))
    })
    render(quick(matches), matches.length ? "Top matches" : "Searching…", true)
    status.textContent = `Searching for ${query}`

    timer = setTimeout(async () => {
      try {
        pagefind ??= import("/pagefind/pagefind.js")
        const { results: hits } = await (await pagefind).search(query)
        const found = await Promise.all(hits.slice(0, 8).map((hit) => hit.data()))
        if (request !== sequence) return
        const seen = new Set(matches.map((link) => normalizedURL(link.url)))
        const combined = quick(matches)
        for (const item of found) {
          const url = normalizedURL(item.url)
          if (seen.has(url)) continue
          seen.add(url)
          combined.push({ data: item, source: "pagefind" })
        }
        render(combined, "Search results", false)
        status.textContent = `${Math.min(combined.length, 8)} results for ${query}`
      } catch {
        if (request !== sequence) return
        pagefind = null
        render(quick(matches), matches.length ? "Top matches" : "Search unavailable", false)
        status.textContent = "The search index could not be loaded"
      }
    }, 90)
  }

  function setExpanded(open) {
    for (const trigger of triggers) trigger.setAttribute("aria-expanded", String(open))
  }

  function openPalette(event) {
    event?.preventDefault()
    if (dialog.open) return
    lastFocus = document.activeElement
    document.querySelector("[data-nav-toggle][aria-expanded='true']")?.click()
    input.value = ""
    showQuickLinks()
    dialog.showModal()
    setExpanded(true)
    input.focus()
  }

  function closePalette() {
    if (dialog.open) dialog.close()
  }

  for (const trigger of triggers) trigger.addEventListener("click", openPalette)
  dialog.querySelector("[data-command-close]").addEventListener("click", closePalette)
  dialog.addEventListener("click", (event) => {
    if (event.target === dialog) closePalette()
  })
  dialog.addEventListener("close", () => {
    clearTimeout(timer)
    sequence += 1
    input.value = ""
    setExpanded(false)
    lastFocus?.focus?.()
  })
  input.addEventListener("input", () => search(input.value.trim()))
  input.addEventListener("keydown", (event) => {
    if (event.key === "Escape") {
      event.preventDefault()
      closePalette()
    } else if (event.key === "ArrowDown" || event.key === "ArrowUp") {
      event.preventDefault()
      setActive(active + (event.key === "ArrowDown" ? 1 : -1), true)
    } else if (event.key === "Enter") {
      const item = options()[active]
      if (item) {
        event.preventDefault()
        item.click()
      }
    }
  })
  results.addEventListener("mousemove", (event) => {
    const item = event.target.closest("[data-command-result]")
    if (item) setActive(options().indexOf(item), false)
  })

  function resetChord() {
    chord = ""
    clearTimeout(chordTimer)
  }

  document.addEventListener("keydown", (event) => {
    if (event.defaultPrevented || event.isComposing || event.repeat) return
    const interactive = event.target.closest?.(
      "a, button, input, textarea, select, [contenteditable]"
    )
    if (interactive || event.metaKey || event.ctrlKey || event.altKey) {
      resetChord()
      return
    }
    const key = event.key.toLowerCase()
    if (key === "/" || key === "?") {
      resetChord()
      openPalette(event)
      return
    }
    const command = shortcuts[chord]?.[key]
    if (chord && command) {
      event.preventDefault()
      resetChord()
      if (command === "theme") document.dispatchEvent(new CustomEvent("site:toggle-theme"))
      else location.assign(command)
      return
    }
    resetChord()
    if (shortcuts[key]) {
      chord = key
      chordTimer = setTimeout(resetChord, 1200)
    }
  })
}
