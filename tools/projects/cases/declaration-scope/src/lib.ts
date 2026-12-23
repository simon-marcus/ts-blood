export interface Box<T> { value: T; next: Box<T> | undefined }
export namespace Inner { export interface Item<T> { t: T } export interface Hidden { h: 1 } }
export const make = <T,>(value: T) => ({ box: { value, next: undefined } as Box<T>, item: { t: value } as Inner.Item<T> });
