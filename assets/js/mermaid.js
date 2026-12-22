// Renders Mermaid diagrams. The runtime loads from the CDN only once a diagram
// scrolls into view, and diagrams re-render in the new palette on theme change.

const { mermaidRuntime: runtime, mermaidIntegrity: integrity } =
  document.querySelector("script[data-mermaid-runtime]")?.dataset ?? {}
const diagrams = document.querySelectorAll(".mermaid")

if (runtime && diagrams.length) {
  for (const element of diagrams) element.dataset.source = element.textContent

  // Renders run one at a time, so a quick theme flip can't interleave two.
  let renderChain = Promise.resolve()
  const render = () => {
    renderChain = renderChain
      .catch(() => {})
      .then(() => {
        const dark = document.documentElement.dataset.theme === "dark"
        mermaid.initialize({
          startOnLoad: false,
          // Mermaid 13 changed its defaults; these keep the earlier font, colors,
          // curves and node widths. Its layout engine has no such setting.
          fontFamily: '"trebuchet ms", verdana, arial, sans-serif',
          theme: dark ? "classic-dark" : "classic",
          curve: "basis",
          flowchart: { useMaxWidth: false, minNodeWidth: 0 },
          sequence: { useMaxWidth: false },
          state: { useMaxWidth: false, minNodeWidth: 0 },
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
    script.integrity = integrity
    script.crossOrigin = "anonymous"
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
