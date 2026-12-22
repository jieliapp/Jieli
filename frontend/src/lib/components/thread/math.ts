import katex from 'katex';
import 'katex/dist/katex-swap.css';

export function typeset(formulas: NodeListOf<HTMLElement>) {
  for (const node of formulas) {
    const source = node.textContent ?? '';
    const width = source.startsWith('$$') || source.startsWith('\\') ? 2 : 1;
    try {
      katex.render(source.slice(width, -width), node, {
        displayMode: node.classList.contains('tex-display'),
        trust: false,
        maxSize: 20
      });
    } catch {
      node.textContent = source;
    }
  }
}
