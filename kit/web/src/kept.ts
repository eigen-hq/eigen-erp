// What this device keeps until the server has it: inputs, and the files that
// belong to them. In the browser's own database, which outlives the page.
type Store = "inputs" | "files";
let opened: Promise<IDBDatabase> | undefined;
const open = () =>
  (opened ??= new Promise<IDBDatabase>((done, no) => {
    const r = indexedDB.open("app", 1);
    r.onupgradeneeded = () => {
      r.result.createObjectStore("inputs" satisfies Store, { keyPath: "id", autoIncrement: true });
      r.result.createObjectStore("files" satisfies Store, { keyPath: "id" });
    };
    r.onsuccess = () => {
      r.result.onclose = () => (opened = undefined);
      done(r.result);
    };
    r.onerror = () => ((opened = undefined), no(r.error));
  }));

async function ask<R>(store: Store, mode: IDBTransactionMode, f: (s: IDBObjectStore) => IDBRequest<R>): Promise<R> {
  const db = await open();
  return new Promise((done, no) => {
    const tx = db.transaction(store, mode, { durability: "strict" }), r = f(tx.objectStore(store));
    tx.oncomplete = () => done(r.result);
    tx.onabort = () => no(tx.error);
  });
}

/** Everything there, in the order it came. */
export const all = <T>(store: Store) => ask(store, "readonly", (s) => s.getAll() as IDBRequest<T[]>);
export const put = (store: Store, row: object) => ask(store, "readwrite", (s) => s.put(row)) as Promise<number>;
export const drop = (store: Store, id: number) => ask(store, "readwrite", (s) => s.delete(id));
