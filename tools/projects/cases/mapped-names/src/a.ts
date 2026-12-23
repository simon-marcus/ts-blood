// The name type of a mapped type can be an intersection. Contextual typing has to look into it.
type Without<T, U> = { [K in keyof T as (K extends U ? never : K) & string]: T[K] };
declare function f<T extends { a: (x: number) => void; b: (x: string) => void }>(x: Without<T, "a">, y: T): T;
f({ b: x => x.length, a: x => x.toFixed() }, { a: x => x.length, b: x => x.toFixed() });
declare function g<T>(x: { [K in keyof T as K & string]: (x: T[K]) => void }, y: T): void;
g({ a: x => x.none }, { a: 1 });
