// The checker makes a declaration for `children`: names, index signatures and messages must be able to read it.
declare namespace JSX {
  interface Element { e: 1 }
  interface IntrinsicElements { div: { [key: string]: number }; p: { children: { a: string } } }
  interface ElementChildrenAttribute { children: {} }
}
declare function Need(props: { title: string; children: string }): JSX.Element;
declare function Index(props: { [key: string]: number } | { other: 1; children: number }): JSX.Element;
declare function Infer<T extends { children: unknown }>(props: T & { use?: (t: T) => void }): JSX.Element;
const a = <Need>text</Need>;
const b = <Index>{"x"}</Index>;
const c = <div>{"x"}</div>;
const d = <p>{1}</p>;
const e = <Infer use={t => { t.children.x; t.none; const { children, other } = t; }}>{{ y: 1 }}</Infer>;
const f = <Need title="a">{1}{2}</Need>;
