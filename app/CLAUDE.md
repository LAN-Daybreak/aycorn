# Aycorn Frontend — Agent Instructions

Frontend-only rules. Cross-layer contracts, commands, and UX invariants live in the root [`CLAUDE.md`](../CLAUDE.md). Paths below are relative to `app/src/`.

## Placement

| What | Where |
|---|---|
| Domain UI, hooks, wire types, query hooks | `features/<owner>/` (queries in `features/<owner>/queries/`), even when consumed by other features |
| Domain-neutral hooks | `hooks/` |
| Pure utilities | `utils/` |
| Library adapters (`cn`) | `lib/` |
| shadcn/registry primitives | `components/ui/` — primitives only, no domain logic |
| Truly cross-domain types (e.g. `BulkResult`) | `types/types.ts` |

- `components/` (non-ui), `queries/`, and `contexts/` are legacy. Don't add to them; move a file to its owning feature when you substantially edit it.
- Shared widgets for a feature live at the feature root — sibling sub-views don't import from each other.
- Split a component past ~250 lines or when it mixes rendering, mutation orchestration, and interaction state — by purpose, not into micro-files.

## TypeScript & React

- Function components only; declare components with `function Name()`, everything else as `const name = () => {}`.
- One component per file; children go in a directory named after the parent (e.g. `features/relationship-types/relationship-types-data-table.tsx` + `relationship-types-data-table/`).
- `@/` imports only; no barrel files; `type` over `interface`; no `any` (use `unknown` and narrow).
- No Zod/runtime-validation libraries. Validate at boundaries by hand (route search, wire mappers).

## Server data (TanStack Query)

- **Never inline `useQuery`/`useMutation` in components.** One hook file per endpoint group owns the URL, query key, serialization, invalidation, and outcome toast.
- **One owning mutation per endpoint.** Don't create a second hook for the same endpoint with different invalidation — extend the owner. It invalidates every affected key (lists, details, facets, pickers).
- Use `useQueryClient()` inside hooks; never import `queryClient` from `main.tsx`.
- **HTTP:** check `res.ok` before decoding; read the error body (JSON or text) like `features/auth/queries/useAuthQuery.ts`; verify endpoint-specific success payloads (a JSON `false` is not success); pass the query `signal` to `fetch`.
- 401 handling is centralized in `features/auth/auth-session.ts` (`installAuthFetchInterceptor`, `isUnauthorizedError`) plus the cache `onError` hooks in `main.tsx`. Don't handle 401 per hook. Inline `400`s (e.g. password policy) are rendered by the form.
- **Wire types vs domain types:** list payloads omit `Body`; detail sends it as a JSON string. Keep list, detail, and write payload types separate and normalize in the query hook — don't widen `Task` to fit.
- Derive request params and the query key from the same normalized filter object (`features/task-filters/hooks/useTaskFilters.ts`, `features/task-filters/date-params.ts`).
- **No optimistic updates** — wait for the server. Two carve-outs, both revert to server state on error: dnd-kit reorder/move (reference: `features/workflows/details/stage-list.tsx`) and toggle switches.
- Bulk outcomes: call `bulkResultToast` once per action with the server's counts.

## Client state & routing

- Server state stays in TanStack Query. React Context holds feature UI state only — never a mutable mirror of query data. No Zustand/Redux.
- Validate route params/search in `validateSearch` (reference: `routes/upcoming.tsx`); don't cast.
- Per-viewer persistence uses the existing `useLocalStorage` (currently in `features/calendar/hooks.ts`; move it to `hooks/` when touched).

## UI

- **Compose existing primitives before writing new ones.** Install missing shadcn components with `npx shadcn@latest add <component>`; never hand-author a Radix wrapper.

| Need | Use |
|---|---|
| Modal form / confirmation | `Dialog` / `AlertDialog` |
| Task or filter side panel | `Drawer` (+ `FilterDrawerFrame` for filters) |
| Mobile sidebar | `Sheet` |
| Searchable picker | `Popover` + `Command`; multi: `MultiSelectCombobox` |
| Dates | `DatePickerInput`, `DateRangePicker`; formatting in `utils/date.ts` |
| Inline rename | `EditableHeader` + `useFocusAndSelect` |
| Loading / empty | `Skeleton` / `Empty` |
| Task bits | `TaskAssignee`, `TaskTypeBadge`, `sharedTaskType` |
| Data-driven colors | `features/stage/stage-palette.ts` |

- **Styling:** Tailwind only. Semantic tokens from `index.css` for chrome (`bg-background`, `text-muted-foreground`, `border-border`…) — no palette colors, no undefined legacy tokens (`bg-bg-secondary`, `text-t-primary`). Data colors come only from `stage-palette.ts` literal classes. `cn()` for conditional classes. Lucide icons. Inline `style` only for computed geometry or library APIs.
- **States:** distinguish pending (skeleton), empty, filtered-empty, and error. Never render "No X yet" while loading.
- **Errors:** every failed action shows a toast; never swallow.
- **Truncated text** (`truncate`, `line-clamp-*`) gets a `Tooltip` with the full text, rendered only when there is content.
- **A11y:** every interactive element is a native `<button>`/link with an accessible name and visible focus. No click-only `div`s.
- **Forms** (rare — see auto-save rule): native `<form>`, labeled inputs, inline validation, duplicate-submit guard (`features/auth/login-page.tsx`, `features/auth/change-password-form.tsx`).

## Bulk selection & toolbars

- Toolbars build on `components/bulk-actions-toolbar-base.tsx`, which owns the container, animation, "{n} selected", clear button, and Delete + confirm. Feature toolbars pass callbacks and add only their action buttons.
- Drag-select comes from `PageContent` (`components/page/Page.tsx`) via `hooks/useSelection.tsx`. Items use `useSharedSelection().getItemProps(id)` and `selectedItemClasses({ ring })` (`ring: false` for table rows). Reference: `components/project/views/kanbanView/kanban-item.tsx`.
- Multi-drag goes through `wrapDragStart` / `wrapDragEnd(consumer, bulkHandler)`.
- **Every dnd-kit draggable carries `data-task-card=""`** (and handles `data-drag-handle=""`), even if not selectable — otherwise the selection rectangle appears mid-drag.

## Drag & drop

- Desktop: whole card is the drag target. Mobile: only a grip handle — split `onTouchStart` out of `listeners` onto a `<button data-drag-handle="" style={{ touchAction: "none" }}>` with `hidden pointer-coarse:flex`. References: `kanban-item.tsx`, `features/task-types/task-type-card.tsx`.
- Click-to-edit inside a draggable relies on `PointerSensor` `activationConstraint: { distance: 4 }` — don't stop `onPointerDown` propagation. Do stop `onKeyDown` propagation on editables so app shortcuts don't fire.
- Always register `KeyboardSensor` (reference: `features/projects/projects-page.tsx`).
- Add `cursor-text` to an `EditableHeader` inside a `cursor-grab` container.
- `EditableHeader`: always rendered on leaf cards; rendered only while `isEditing` on navigation cards (e.g. `features/workflows/list/workflow-card.tsx`) so clicks still navigate.

## Gotchas

- **Portalled overlays bubble through the React tree.** A dialog/menu rendered inside a clickable card fires the card's `onClick`. Render it as a sibling of the clickable element (fragment), not a descendant.
- **Task types are global** — every type is usable on every task. Pickers use `useTaskTypesQuery()`; `useProjectTaskTypesQuery(projectId)` only feeds project filters (types already in use). `features/task/properties/select-task-type.tsx` renders an "Uncategorized" group; the task types page does not.
- **Assignees:** pickers use `useAssigneesQuery()` (users ∪ task assignees); filter drawers use `useTaskFacetsQuery()` (task values only). Mutations that can introduce a new assignee invalidate `["assignees"]`.
- `features/task/task-editor-drawer.tsx` commits the editor explicitly before close resets context — keep that when deduplicating it with `features/task/task-page/`.

## Do not copy

- The three `NewTaskEditorDrawer` copies, the two `DeleteProjectDialog`s, kanban vs list assignee pills, `components/project/views/listView/list-view/list-view-task-name.tsx` (use `EditableHeader`) — consolidate instead of adding another.
- Bulk mutations split across `queries/useTaskMutation.ts` and `features/upcoming/queries/useUpcomingBulkMutation.ts` (divergent invalidation), and broad optimistic cache rewrites in `useTaskMutation.ts`.
- JSON decoding without `res.ok` (`queries/useTaskQuery.ts`, `queries/useChecklistMutation.ts`); duplicated fetch boilerplate in `features/projects/queries/useProjectFolderMutation.ts` / `features/task-types/queries/useTaskTypeCategoryMutation.ts`.
- Mutable entity mirrors in `contexts/`; the unvalidated search cast in `routes/project.$projectId.tsx`.
- `features/calendar/helpers.ts` (monolith), `features/calendar/schemas.ts`, local color maps (`features/calendar/views/weekView/event-block.tsx`), click-only `div`s in the week view, `components/ui/responsive-modal.tsx`, `components/ui/date-time-picker.tsx`.
- The grouped DnD controller duplicated in `features/projects/projects-page.tsx` / `features/task-types/task-types-page.tsx`.
