// Renders Mermaid diagrams. The runtime loads from the CDN only once a diagram
// scrolls into view, and diagrams re-render in the new palette on theme change.

const runtime = document.querySelector("script[data-mermaid-runtime]")?.dataset
  .mermaidRuntime
const diagrams = document.querySelectorAll(".mermaid")

if (runtime && diagrams.length) {
  for (const element of diagrams) element.dataset.source = element.textContent

  // Renders run one at a time, so a quick theme flip can't interleave two.
  let renderChain = Promise.resolve()
  const render = () => {
    renderChain = renderChain
      .catch(() => {})
      .then(() => {
        mermaid.initialize({
          startOnLoad: false,
          theme: document.documentElement.dataset.theme === "dark" ? "dark" : "default",
          flowchart: { useMaxWidth: false },
          sequence: { useMaxWidth: false },
          state: { useMaxWidth: false },
          class: { useMaxWidth: false },
          er: { useMaxWidth: false }
        })
        for (const element of diagrams) {
          if (!element.dataset.source) continue
          delete element.dataset.processed
          element.innerHTML = element.dataset.source
        }
        return mermaid.run()
      })
    return renderChain
  }

  let loading = false
  const observer = new IntersectionObserver((entries) => {
    if (entries.some((entry) => entry.isIntersecting)) load()
  })
  for (const element of diagrams) observer.observe(element)

  function load() {
    if (loading) return
    loading = true
    const script = document.createElement("script")
    script.src = runtime
    script.async = true
    script.addEventListener("load", () => {
      if (typeof mermaid === "undefined") {
        loading = false
        script.remove()
        return
      }
      observer.disconnect()
      document.addEventListener("site:theme-change", render)
      render().catch(() => {})
    })
    script.addEventListener("error", () => {
      loading = false
      script.remove()
    })
    document.head.append(script)
  }
}
