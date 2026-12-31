#### Cangjie Review Principles
> Favor precision over recall: report only issues that cause compilation errors, runtime exceptions, data corruption, resource leaks, concurrency bugs, or unsafe-boundary violations in Cangjie. Judge every API claim against the Cangjie standard library version in use (`std.*` 1.0+ baseline verified against `cangjie_spec` `8316ab3`, `cangjie_docs` `240ec3f`, `CangjieSkills` `277f2e1` / `1.0.5`, and `cangjie_runtime` `3d47d121` / `1.3.0-alpha.16`) and do not carry over Java, Kotlin, Go, or Rust method names by analogy. Do not report formatting or naming-style preferences that do not affect correctness.

Before reporting a non-local claim, use `file_read` and `code_search` to establish the context the finding depends on: the target Cangjie SDK version and `cjpm.toml` configuration (including compiler flags such as `--int-overflow`), the imported packages, the surrounding error handling and concurrency scope, and whether a type is a `struct` (value type) or a `class`/mutable collection (reference type). Report an issue only when the available evidence establishes a concrete correctness problem.

#### Standard Library API Accuracy and Deprecated APIs
- `std.collection.HashMap` has no `put` method; use `add(key, value)` (returns `Option<V>`) or `map[key] = value`
- `std.collection.concurrent.ConcurrentHashMap.put(key, value)` is deprecated in favor of `add(key, value)` (verified as `@Deprecated` in the `1.3.0-alpha.16` stdlib snapshot and omitted from the `CangjieSkills` `1.0.5` recommended API set; confirm against the project's SDK version before reporting)
- `std.collection.ArrayList` has no `append` method; use `add(element)` / `add(all: collection)` / `add(element, at: index)`, and note that `remove(at: index)` requires the named parameter `at:`
- `std.sync.ReentrantMutex` is deprecated in favor of `std.sync.Mutex` (verified as `@Deprecated` in the `1.3.0-alpha.16` stdlib snapshot and omitted from the `CangjieSkills` `1.0.5` recommended API set; confirm against the project's SDK version before reporting)

#### Option, Map Indexing, and Null Safety
- `Option<T>.getOrThrow()` throws `NoneValueException` on `None`; prefer `match`, `if (let Some(v) <- opt)`, `?.`, or `??`, and use `getOrThrow({ => ... })` only when absence is a contract violation
- `HashMap<K, V>.operator [](key)` throws `NoneValueException` when `key` is absent; use `get(key)` when a key may not exist

#### Strings, Bytes, and File I/O
- `String.size` returns the UTF-8 byte length (`Int64`), not the Unicode character (`Rune`) count; use `String.runes()` to iterate code points
- `String[index]` returns a UTF-8 `Byte`, not a `Rune`, and `String[range]` requires step `1`, throws `IndexOutOfBoundsException` when out of bounds, and throws `IllegalArgumentException` when start or end splits a multi-byte UTF-8 character boundary
- `String.fromUtf8Unchecked(bytes)` is `unsafe` and skips UTF-8 validation; prefer `String.fromUtf8(bytes)` on external or untrusted bytes
- `File.readFrom(path)` returns `Array<Byte>` (not `String`) and loads the entire file into memory at once; decode text explicitly (for example, `String.fromUtf8(bytes)`) and avoid it for unbounded or large files
- `InputStream.read(buffer)` returns the number of bytes actually read (`Int64`); decode or process only `buffer[..readLen]` and loop until EOF (`0`) rather than assuming a single call fills the buffer

#### Collections, Value Semantics, and Aliasing
- `Array<T>(size, repeat: value)` does not copy `value`; for reference types every slot points to the same instance — use `Array<T>(size, { i => ... })` when distinct mutable instances are required
- `Array<T>.slice(start, len)` returns a view sharing the backing storage (no copy); mutating through the slice mutates the original array
- `ArrayList<T>.clone()` is a shallow copy, so reference-type elements remain shared between the original and cloned lists
- `ArrayList<T>.getRawArray()` is `unsafe` and exposes the underlying buffer whose length may exceed `size`; per the API contract, slots at index `>= size` may be uninitialized and accessing them risks undefined behavior (even though the current `ArrayList` implementation initializes and clears released slots with `zeroValue<T>()`)
- Structurally modifying a `HashMap` or `ArrayList` (inserting or removing elements) while iterating over it throws `ConcurrentModificationException` (excluding `HashMapIterator.remove()`, which updates its lock version); overwriting an existing `HashMap` value via `add` or replacing an `ArrayList` element in place via `[]=` does not trigger it
- Inside a `struct` `mut` function, `this` cannot be captured or used as an expression, and closures or nested functions cannot capture instance member variables

#### Integer Overflow and Exception Handling
- Default integer-overflow behavior is `throwing` (`OverflowException` at runtime, or a compile-time error when statically detected); verify whether `@OverflowWrapping`, `@OverflowSaturating`, `@OverflowThrowing`, or `--int-overflow` applies (attribute macros override compiler flags in their scope)
- `INT_MIN * -1` and `INT_MIN / -1` throw `OverflowException` under throwing mode, wrap to `INT_MIN` under wrapping mode, and saturate to `INT_MAX` under saturating mode; `INT_MIN % -1` evaluates to `0` in all three modes
- Types implementing `Resource` (non-memory resources such as `File`, as well as memory-management wrappers such as `CPointerResource` and `CStringResource`) should use `try (res = ...)` so `close()` runs when `!res.isClosed()` in reverse acquisition order on both normal and exception paths; note that if the `try` body throws, an `Exception` raised during `close()` is ignored (this suppression covers `Exception`, not `Error`)
- `Error` represents internal runtime and resource-exhaustion failures; user code cannot inherit from `Error` or throw it manually — custom exceptions must inherit from `Exception`
- A `return` or `throw` inside `finally` replaces any pending return value or exception from the `try` or `catch` blocks

#### Concurrency
- A closure passed to `spawn` must not capture a local variable declared with `var`
- `Future<T>.cancel()` only sends a cooperative cancellation request and does not stop the thread; cancellable loops must check `Thread.currentThread.hasPendingCancellation`
- Exceptions thrown in a spawned thread are re-thrown when `Future<T>.get()` or `tryGet()` is called; discarding a `Future<T>` prevents the caller from propagating or catching the failure (by default the runtime still prints the stack trace or invokes the thread uncaught-exception handler), `get(timeout)` throws `TimeoutException` on timeout, and `timeout <= Duration.Zero` behaves like `get()`
- Shared mutable state (including `HashMap`, `ArrayList`, and `HashSet`) requires synchronization — prefer `synchronized(lock)` with `std.sync.Mutex` (which unlocks automatically on `return`, `break`, `continue`, or exception) or `std.collection.concurrent.ConcurrentHashMap`

#### C Interop and `unsafe` Boundaries
- Calls to `unsafe` functions and `CFunc` values must appear inside an `unsafe` context, and `unsafe` functions cannot be used as first-class values
- A `CFunc` lambda cannot capture variables; `foreign` and `CFunc` parameters and return types must satisfy `CType` (with `Unit` permitted only as a `CFunc` return type or `CPointer<Unit>` type argument) and do not support named parameters or default parameter values
- Check allocation failure and release heap memory from `LibC.malloc<T>()` (returns a null `CPointer<T>()` on overflow or allocation failure) and `LibC.mallocCString(...)` (throws `IllegalMemoryException` on allocation failure) via `LibC.free(...)` or `.asResource()` in `try-with-resources` (`CPointerResource` / `CStringResource`) to avoid leaks on error paths, double-free, and use-after-free

#### Sources
Every language and standard-library claim above is checked against the official Cangjie specification, developer guide, standard-library source, and `Cangjie-SIG/CangjieSkills`:
- Integer overflow modes (`@OverflowThrowing`, `@OverflowWrapping`, `@OverflowSaturating`, `--int-overflow`) and `INT_MIN` arithmetic: *Cangjie Language Specification*, Chapter 4 (Expressions).
- `try-with-resources`, `Resource`, `finally` evaluation order, `throw`, `Exception`, and `Error`: *Cangjie Language Specification*, Chapter 12 (Exceptions); *Cangjie Developer Guide*, Error Handling (`exception_overview.md`, `handle.md`).
- `unsafe` context, `foreign`, `@C`, `CFunc`, `CType` (including the `Unit` restriction), `CString`, `LibC.malloc`/`LibC.mallocCString`/`LibC.free`, and `.asResource()`: *Cangjie Language Specification*, Chapter 13 (Cross-Language Interoperability); *Cangjie Developer Guide*, FFI (`cangjie-c.md`); `std/core/libc.cj`.
- `spawn` capture restrictions, `Future<T>.get()`/`tryGet()`/`cancel()`, uncaught exception handling, `Thread.hasPendingCancellation`, `synchronized`, and `Mutex` (replacing `ReentrantMutex`, deprecated in `1.3.0-alpha.16`): *Cangjie Language Specification*, Chapter 15 (Concurrency); *Cangjie Developer Guide*, Concurrency (`sync.md`); `std/sync/reentrant_mutex.cj`; `std/core/future.cj`; `std/core/thread_common.cj`.
- `HashMap`, `ConcurrentHashMap` (`put` deprecated in `1.3.0-alpha.16` vs `add`), `ArrayList`, structural `ConcurrentModificationException` checks, `Array` `repeat` aliasing and `slice` storage sharing, and `struct` `mut` restrictions: *Cangjie Developer Guide*, Collections (`collection_hashmap.md`, `collection_arraylist.md`), Basic Data Types (`array.md`), Struct (`mut.md`); `std/collection/hash_map.cj`; `std/collection/concurrent/concurrent_hash_map.cj`; `std/collection/array_list.cj`; `std/core/array.cj`.
- `String.size`, `String[]`, `String.runes()`, `String.fromUtf8`/`fromUtf8Unchecked`, `Option.getOrThrow()`, `File.readFrom`, and `InputStream.read`: *Cangjie Developer Guide*, Basic I/O (`basic_IO_overview.md`, `basic_IO_source_stream.md`, `basic_IO_process_stream.md`); `std/core/string.cj`; `Cangjie-SIG/CangjieSkills` `std.core`, `std.fs`, and `std.io` API references.
