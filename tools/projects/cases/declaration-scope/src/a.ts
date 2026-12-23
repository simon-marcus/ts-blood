// The names in a printed signature are looked up from a scope that the checker makes.
import { make } from "./lib";
import * as lib from "./lib";
export function wrap<T>(value: T) { return <U,>(other: U) => ({ a: make(value), b: [make(other)] as const, c: null! as lib.Inner.Hidden }); }
class Local { private p = 1 }
export const local = <T,>(t: T) => ({ get: () => new Local(), all: [t, make(t).box] as const });
export default (n: number) => class { private x = n };
