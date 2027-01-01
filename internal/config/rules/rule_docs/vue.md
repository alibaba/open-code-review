> Favor precision over recall: report only defects that are likely to cause incorrect rendering, lost reactivity, one-way data-flow violations, resource leaks, XSS, hydration mismatches, or material production impact. Do not report formatting, identifier naming, SFC section order, or style nits that `eslint-plugin-vue`, `vue-tsc`, Prettier, or the project formatter already govern, and do not rewrite a working Options API component into Composition API / `<script setup>` (or the reverse) as a preference. This rule covers Vue Single-File Components (`.vue`). Account for Vue 3 Composition API / `<script setup>` versus Options API, and for the Vue version, before raising API-specific findings. Stay silent when the surrounding script, template, or parent contract is too incomplete to confirm a defect.

#### Reactivity Loss
- Destructuring `defineProps()` (or a saved `props` object) so a binding stops updating: on Vue < 3.5 the compiler does not make that destructure reactive; even on Vue 3.5+, a later `const { foo } = props` of the props object is a plain snapshot. Flag the same pattern on a `reactive()` object, Pinia store, or other reactive source taken apart without `toRefs()` / `toRef()` / `storeToRefs()`
- Replacing a `reactive()` binding (`state = { ... }`) instead of mutating its properties or using `Object.assign`, so watchers, computed values, and the template keep the old proxy
- Reading a `ref` / `computed` in `<script>` without `.value` (including `watch` / `computed` callbacks and composables), so the code compares or passes the wrapper object. Templates auto-unwrap; do not flag template text, `v-bind`, or `v-model` that omit `.value`
- Do not flag Vue 3.5+ compiled `defineProps()` destructure when the project is on Vue 3.5 or newer, `storeToRefs` / `toRefs` already applied, or a one-shot read that is not meant to stay live

#### Prop Mutation and One-Way Data Flow
- Assigning to a prop (`props.foo = ...`, `this.propName = ...`) instead of emitting (`update:foo`, `defineEmits`) or using `defineModel`
- Mutating a nested object or array received as a prop (`props.user.name = ...`, `props.items.push(...)`) so the parent's state changes without an emit, breaking one-way data flow and making the parent re-render from an unexpected writer
- Options API `props` / `this.$props` mutation in `created`, `mounted`, or methods, including filling in defaults by writing onto the prop instead of a local `data` / `ref` copy
- Do not flag mutating the ref returned by `defineModel`, a local copy created for that purpose, or an emit whose payload is a new object rather than the prop itself

#### Watchers and Computed
- Side effects, async work, or state mutation inside `computed` (fetches, `emit`, writes to other refs). `computed` must be a pure derivation; put effects in `watch` / `watchEffect` / lifecycle hooks
- `watch` / `watchEffect` that start async work without `onCleanup` (or an equivalent abort/generation token), so a stale response can apply after the source changed or the component unmounted, or that write back into a dependency and create an infinite update loop
- `{ deep: true }` (or a `watchEffect` that walks a large reactive tree) on a whole store, form, or list when a narrower source would do, and the walk is hot enough to matter
- Do not flag a computed that only reads other computed/ref values, a watcher whose cleanup is already registered, or a deep watch on a small locally owned object

#### Template and Rendering Correctness
- `v-for` without a stable `:key`, or using the array index as `key` on a list that can reorder, filter, or hold per-item DOM/component state (inputs, local refs), so Vue reuses the wrong instance
- `v-if` and `v-for` on the same element: in Vue 3, `v-if` has higher precedence, so the `v-for` alias is not in scope and the branch is wrong. Move the `v-if` to a wrapper or a `<template>` around the `v-for`
- Missing `v-bind` / `:` on a boolean or dynamic HTML attribute (`disabled="false"`, `src="user.url"`), so the attribute is the literal string and stays present/truthy, or a Vue 3 event-modifier mistake such as `.native` (removed), `.prevent` combined with `.passive` (preventDefault does not run), or `@click="handler()"` dropping the event the handler needs
- Do not flag index keys on a static, never-reordered list with no per-item state, or a modifier that is the documented equivalent of the handler body (`@submit.prevent` when the handler does not call `preventDefault` itself)

#### Security and XSS
- `v-html` interpolating untrusted or insufficiently sanitized HTML (user input, query params, third-party payloads). Vue does not sanitize `v-html`
- Dynamic `:href`, `:src`, `:xlink:href`, or `:formaction` bound to untrusted data without a scheme allowlist, allowing `javascript:` / `data:` URLs
- `<component :is>` (or `resolveDynamicComponent`) with an unvalidated, attacker-controlled name or object, which can mount an arbitrary local/global component
- `v-bind="untrustedObject"` on an element or component when the object can supply `innerHTML`, `on*` listeners, or other sensitive attrs
- Do not flag `v-html` of a trusted, already-sanitized CMS field, a hardcoded component-name allowlist before `:is`, or `:href` bound to a path the code already validates as relative/http(s)

#### Lifecycle and Resource Leaks
- DOM `addEventListener`, `setInterval` / `setTimeout`, `ResizeObserver` / `IntersectionObserver` / `MutationObserver`, WebSockets, EventSource, or store/bus subscriptions registered in `setup`, `onMounted`, or Options API `created` / `mounted` without matching teardown in `onUnmounted` / `onBeforeUnmount` (`beforeUnmount` / `unmounted`)
- `async setup()` that registers lifecycle hooks after the first `await` (those registrations are too late and Vue warns), or that is used as an async dependency without a parent `<Suspense>` when the surrounding app actually relies on that boundary to render
- Do not flag listeners attached to an element Vue owns via `ref` that disappear with the vnode, `onUnmounted` cleanup that is already present, or `await` in `setup` when a `<Suspense>` ancestor is in the same change or an established app layout

#### SSR Hydration Mismatches
- `window`, `document`, `localStorage`, `navigator`, or other client-only globals read during `setup`, `render`, or the template without a client guard (`onMounted`, `<ClientOnly>`, `import.meta.client` / `process.client`), so SSR throws or emits different markup than the client
- Non-deterministic initial render values (`Date.now()`, `Math.random()`, `toLocaleString()` without a pinned locale, ids from `Math.random()`) that make server HTML disagree with the first client render
- Branching the initial tree on client-only state (`v-if="isMobile"` from `window.innerWidth` evaluated at setup) so the hydrated DOM does not match
- Do not flag access inside `onMounted` / `onBeforeMount` after hydration, `import.meta.env` compile-time constants, or values produced with `useId()` / a server-safe id helper
