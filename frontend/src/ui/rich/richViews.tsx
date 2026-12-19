/**
 * @file richViews.tsx
 * @description How the compose set's nodes are drawn in the editor, for a mail and for a signature: paragraphs and the heading (with their alignment), lists nested up to four levels (a flat list of items, indented and counted here), quotes, links, a horizontal line, a picture (PictureElement), the forwarded message's header block (small, sans), and a run of text with its marks, colour, highlight and size.
 * Used by: ComposeEditor, SignatureEditor.
 */
import { Element, Node } from 'slate';
import { ReactEditor, useSelected, useSlateStatic, type RenderElementProps, type RenderLeafProps } from 'slate-react';
import { isForwardHeader } from '@/lib/forwardHeader';
import { PictureElement } from './PictureElement';

/** The forwarded message's header block: small, sans, tight, with its labels in medium weight. */
/** The `--` line that opens a signature: some air above it, none below, so the signature sits right under it like a text signature (the paragraphs of the editor are 12 px apart). */
const SIGNATURE_RULE = '!mb-0 pt-3';
const FORWARD_HEADER = 'my-1 text-[13px] leading-[1.45] text-[var(--ink-2)] [font-family:var(--font-sans)] [&_strong]:font-semibold [&_strong]:text-[var(--ink)]';
const BULLETS = ['list-disc', 'list-[circle]', 'list-[square]', 'list-disc'];

/** A list item. The editor keeps a list flat, so a nested item is indented here, and a numbered one counts its place among the items at its own depth since the last shallower one (each nested list starts again at 1). */
function ListItemView({ attributes, children, element }: RenderElementProps) {
  const editor = useSlateStatic();
  const path = ReactEditor.findPath(editor, element);
  const parent = Node.parent(editor, path);
  const depth = element.type === 'list-item' ? (element.depth ?? 0) : 0;
  let kind = element.type === 'list-item' ? element.list : undefined;
  let n = 1;
  if (Element.isElement(parent) && (parent.type === 'bulleted-list' || parent.type === 'numbered-list')) {
    for (let i = (path[path.length - 1] ?? 0) - 1; i >= 0; i--) {
      const before = parent.children[i];
      const d = before?.depth ?? 0;
      if (d < depth) break;
      if (d === depth) {
        n++;
        // A nested list of the other kind says so on its first item; the items after it are in it until a shallower one.
        if (depth > 0 && before?.list) kind = before.list;
      }
    }
    if (depth === 0 || !kind) kind = parent.type;
  }
  const numbered = kind === 'numbered-list';
  return (
    <li {...attributes} value={numbered ? n : undefined} style={depth > 0 ? { marginLeft: `${depth * 1.5}rem` } : undefined} className={numbered ? undefined : BULLETS[depth]}>
      {children}
    </li>
  );
}

export function RichElementView({ attributes, children, element }: RenderElementProps) {
  switch (element.type) {
    case 'heading':
      return (
        <h3 {...attributes} style={element.align ? { textAlign: element.align } : undefined} className="text-[18px] font-semibold leading-[27px]">
          {children}
        </h3>
      );
    case 'bulleted-list':
      return (
        <ul {...attributes} className="mb-3 list-disc pl-6">
          {children}
        </ul>
      );
    case 'numbered-list':
      return (
        <ol {...attributes} className="mb-3 list-decimal pl-6">
          {children}
        </ol>
      );
    case 'list-item':
      return <ListItemView attributes={attributes} element={element}>{children}</ListItemView>;
    case 'quote':
      return (
        <blockquote {...attributes} className="mb-3 border-l-2 border-[var(--line-2)] pl-3.5 text-[var(--ink-2)]">
          {children}
        </blockquote>
      );
    case 'link':
      return (
        <a {...attributes} href={element.url} className="text-[var(--ink)] underline decoration-[var(--line-2)] underline-offset-2">
          {children}
        </a>
      );
    case 'image':
      return <PictureElement attributes={attributes} element={element}>{children}</PictureElement>;
    case 'rule':
      return <RuleView attributes={attributes}>{children}</RuleView>;
    default:
      return (
        <p {...attributes} className={element.type === 'paragraph' ? (isForwardHeader(Node.string(element)) ? FORWARD_HEADER : Node.string(element) === '--' ? SIGNATURE_RULE : undefined) : undefined} style={element.type === 'paragraph' && element.align ? { textAlign: element.align } : undefined}>
          {children}
        </p>
      );
  }
}

/** A horizontal line: one unit, outlined when it is selected. */
function RuleView({ attributes, children }: Pick<RenderElementProps, 'attributes' | 'children'>) {
  const selected = useSelected();
  return (
    <div {...attributes} className="my-3" data-testid="compose-rule">
      <div contentEditable={false} className={`py-2 ${selected ? 'rounded outline outline-2 outline-[var(--coral-line)]' : ''}`}>
        <hr className="m-0 border-0 border-t border-[var(--line-2)]" />
      </div>
      {children}
    </div>
  );
}

const SIZES = { small: '0.85em', large: '1.3em' } as const;

export function RichLeafView({ attributes, children, leaf }: RenderLeafProps) {
  let out = children;
  // Colours are the mail's own content colours (lib/mailColors), so they are drawn as written.
  if (leaf.color || leaf.bg || leaf.size) out = <span style={{ color: leaf.color, backgroundColor: leaf.bg, fontSize: leaf.size ? SIZES[leaf.size] : undefined }}>{out}</span>;
  if (leaf.strike) out = <s>{out}</s>;
  if (leaf.underline) out = <u>{out}</u>;
  if (leaf.italic) out = <em>{out}</em>;
  if (leaf.bold) out = <strong className="font-semibold">{out}</strong>;
  return <span {...attributes}>{out}</span>;
}
