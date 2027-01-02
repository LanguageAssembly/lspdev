import { enhanceAllSvgHighlighting } from "./highlights.js";
import { installViewer } from "./viewer.js";

const FRAME_CLASS = "mermaid-zoomable";
const ACTIONS_ATTR = "data-mermaid-panzoom-actions";
const INDEX_ATTR = "data-mermaid-panzoom-index";
const SHOW_INLINE_ACTIONS_ATTR = "data-mermaid-fullscreen-callout";

const viewer = installViewer();
const sourceByFrame = new WeakMap();
let pageObserver = null;

function shouldShowInlineActions(frame) {
  return Boolean(
    frame.closest(`[${SHOW_INLINE_ACTIONS_ATTR}="true"], .mermaid-fullscreen-callout`),
  );
}

function openFrame(frame) {
  const block = frame.querySelector(":scope > .mermaid");
  if (!block) return undefined;
  return viewer.openBlock(block, sourceByFrame.get(frame) || "");
}

// Zensical replaces the fence with a new element that draws the diagram in a
// closed shadow root, and a shadow host does not display its own children. So
// the controls live in a frame around the block. The frame also survives that
// replacement, and it keeps the button's text out of the diagram source.
function createFrame(block) {
  const frame = document.createElement("div");
  frame.className = FRAME_CLASS;
  frame.title = "Open fullscreen diagram viewer";
  block.replaceWith(frame);
  frame.appendChild(block);

  const trigger = document.createElement("button");
  trigger.type = "button";
  trigger.className = "mermaid-zoom-trigger";
  trigger.textContent = "Fullscreen";
  trigger.setAttribute("aria-label", "Open fullscreen diagram viewer");
  frame.appendChild(trigger);

  // The button's own click bubbles up to the frame.
  frame.addEventListener("click", () => void openFrame(frame));

  if (shouldShowInlineActions(frame)) {
    const actions = document.createElement("div");
    actions.className = "mermaid-zoom-actions";
    actions.setAttribute(ACTIONS_ATTR, "true");
    actions.innerHTML = `
      <button type="button" class="mermaid-zoom-actions__button">Open fullscreen diagram</button>
      <span class="mermaid-zoom-actions__hint">Pan with two-finger scroll. Zoom with pinch or Ctrl/Cmd + wheel.</span>
    `;
    actions.querySelector("button").addEventListener("click", () => void openFrame(frame));
    frame.insertAdjacentElement("afterend", actions);
  }

  return frame;
}

function enhanceMermaidBlock(block, blockIndex = -1) {
  if (!(block instanceof HTMLElement)) return;
  // The viewer can hold the live diagram itself while it is open.
  if (block.closest(".mermaid-panzoom-overlay")) return;

  const source = block.querySelector(":scope > code")?.textContent || "";
  if (blockIndex >= 0) block.setAttribute(INDEX_ATTR, String(blockIndex));

  const parent = block.parentElement;
  const frame = parent?.classList.contains(FRAME_CLASS) ? parent : createFrame(block);
  if (source) sourceByFrame.set(frame, source);

  // Reaches only diagrams outside a closed shadow root.
  enhanceAllSvgHighlighting(block);
}

function enhanceAllMermaidBlocks(root = document) {
  const blocks = Array.from(root.querySelectorAll?.(".mermaid") || []);
  if (root instanceof HTMLElement && root.matches(".mermaid")) blocks.unshift(root);
  const indices = new Map(Array.from(document.querySelectorAll(".mermaid"), (block, index) => [block, index]));
  blocks.forEach((block) => enhanceMermaidBlock(block, indices.get(block) ?? -1));
}

function installObserver() {
  pageObserver?.disconnect();
  pageObserver = new MutationObserver((mutations) => {
    const affectedBlocks = new Set();

    for (const mutation of mutations) {
      if (mutation.target instanceof HTMLElement) {
        const parentMermaid = mutation.target.closest(".mermaid");
        if (parentMermaid) affectedBlocks.add(parentMermaid);
      }

      for (const node of mutation.addedNodes) {
        if (!(node instanceof HTMLElement)) continue;
        const closestMermaid = node.closest(".mermaid");
        if (closestMermaid) affectedBlocks.add(closestMermaid);
        if (node.matches(".mermaid")) affectedBlocks.add(node);
        node.querySelectorAll(".mermaid").forEach((block) => affectedBlocks.add(block));
      }
    }

    if (affectedBlocks.size === 0) return;
    const indices = new Map(Array.from(document.querySelectorAll(".mermaid"), (block, index) => [block, index]));
    affectedBlocks.forEach((block) => {
      enhanceMermaidBlock(block, indices.get(block) ?? -1);
    });
  });

  pageObserver.observe(document.body, { childList: true, subtree: true });
}

function boot() {
  enhanceAllMermaidBlocks();
  installObserver();
}

if (typeof document$ !== "undefined" && document$.subscribe) {
  document$.subscribe(() => {
    window.requestAnimationFrame(boot);
  });
} else {
  document.addEventListener("DOMContentLoaded", boot);
}
