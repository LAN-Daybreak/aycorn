# Aycorn Frontend — Agent Instructions

Frontend-only rules. Cross-layer contracts, commands, and UX invariants live in the root [`CLAUDE.md`](../CLAUDE.md). Paths below are relative to `app/src/`.

## Placement

| What | Where |
|---|---|
| Domain UI, hooks, wire types, query hooks | `features/<owner>/` (queries in `features/<owner>/queries/`), even when consumed by other features |
| Shared cross-feature UI (layout, toolbars, delete dialogs, grouped board) | `components/` |
| Domain-neutral hooks | `hooks/` |
| Pure utilities & shared API/query helpers | `utils/` |
| Library adapters (`cn`) | `lib/` |
| shadcn/registry primitives | `components/ui/` — primitives only, no domain logic |
| Truly cross-domain types (e.g. `BulkResult`) | `types/types.ts` |

- `queries/` and `contexts/` are legacy. Don't add to them; move a file to its owning feature when you substantially edit it.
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
- **HTTP:** use `@/utils/api` (`apiJson`, `apiArray`, `apiVoid`), which wrap `fetch` with `credentials: "same-origin"`, optional `signal`, JSON/text error parsing, and `HttpError` throws on non-OK responses. (Auth hooks in `features/auth/queries/useAuthQuery.ts` call `fetch` directly for auth-specific error/session handling and set `gcTime: 0`.) Verify endpoint-specific success payloads (a JSON `false` is not success).
- Ordered grouping endpoints (`/api/project-folder`, `/api/task-type-category`) share `useOrderedGroupQuery` / `useOrderedGroupMutation` (`utils/useOrderedGroup.ts`).
- 401 handling & logout cleanup are centralized in `features/auth/auth-session.ts` (`installAuthFetchInterceptor`, `clearAuthSession`, `isAuthSessionCurrent`, `isUnauthorizedError`) plus the cache `onError` hooks and `BroadcastChannel("aycorn-auth")` listener in `main.tsx`. Don't handle 401 per hook; guard cache-mutating `onSuccess`/`onError` callbacks with `isAuthSessionCurrent`. Inline `400`s (e.g. password policy) are rendered by the form.
- **Wire types vs domain types:** list payloads omit `Body`; detail sends it as a JSON string. Keep list, detail, and write payload types separate and normalize in the query hook — don't widen `Task` to fit.
- Derive request params and the query key from the same normalized filter object (`features/task-filters/hooks/useTaskFilters.ts`, `features/task-filters/date-params.ts`).
- **No optimistic updates** — wait for the server. Two carve-outs, both revert to server state on error: dnd-kit reorder/move (reference: `features/workflows/details/stage-list.tsx`) and toggle switches.
- Bulk outcomes: call `bulkResultToast` (`utils/bulk-result-toast.ts`) once per action with the server's counts.

## Client state & routing

- Server state stays in TanStack Query. React Context holds feature UI state only — never a mutable mirror of query data. No Zustand/Redux.
- Validate route params/search in `validateSearch` (reference: `routes/upcoming.tsx`); don't cast.
- Per-viewer persistence uses `hooks/useLocalStorage.ts` (and `hooks/useCollapsedIds.ts` for collapsible group sections).

## UI

- **Compose existing primitives before writing new ones.** Install missing shadcn components with `npx shadcn@latest add <component>`; never hand-author a Radix wrapper.

| Need | Use |
|---|---|
| Modal form / confirmation | `Dialog` / `AlertDialog` |
| Delete confirmation / transfer / bulk remap | `ConfirmDeleteDialog`, `TransferDeleteDialog`, `BulkDeleteWithTransferDialog` (+ `TaskMappingGrid`) in `components/` |
| Task or filter side panel | `Drawer` (+ `FilterDrawerFrame` for filters) |
| Mobile sidebar | `Sheet` |
| Searchable picker | `Popover` + `Command`; multi: `MultiSelectCombobox` |
| Dates | `DatePickerInput`, `DateRangePicker`; formatting in `utils/date.ts` |
| Inline rename | `EditableHeader` + `useFocusAndSelect` |
| Grouped sortable board | `useGroupedSortableBoard`, `DraggableGroupCard` (`components/grouped-board/`), `CollapsibleGroupSection` |
| Loading / empty | `Skeleton` / `Empty` |
| Task bits | `TaskAssignee`, `TaskTypeBadge`, `sharedTaskType`, `NewTaskEditorDrawer` |
| Data-driven colors | `features/stage/stage-palette.ts` |

- **Styling:** Tailwind only. Semantic tokens from `index.css` for chrome (`bg-background`, `text-muted-foreground`, `border-border`…) — no palette colors, no undefined legacy tokens (`bg-bg-secondary`, `text-t-primary`). User-selectable color themes live in `styles/themes/*.css` (scoped to `:root[data-theme="<id>"]` / `[data-theme-preview="<id>"]`) and are registered in `features/theme/theme-registry.ts` + `server/internal/models/theme.go` (no DB migration needed to add a theme). Data colors come only from `stage-palette.ts` literal classes. `cn()` for conditional classes. Lucide icons (use `DynamicIcon` in `features/icon-picker/dynamic-icon.tsx` for icon-by-name rendering — never `lucide-react/dynamic`). Inline `style` only for computed geometry or library APIs.
- **States:** distinguish pending (skeleton), empty, filtered-empty, and error. Never render "No X yet" while loading.
- **Errors:** every failed action shows a toast; never swallow.
- **Truncated text** (`truncate`, `line-clamp-*`) gets a `Tooltip` with the full text, rendered only when there is content.
- **A11y:** every interactive element is a native `<button>`/link with an accessible name and visible focus. No click-only `div`s.
- **Forms** (rare — see auto-save rule): native `<form>`, labeled inputs, inline validation, duplicate-submit guard (`features/auth/login-page.tsx`, `features/auth/change-password-form.tsx`).

## Bulk selection & toolbars

- Toolbars build on `components/bulk-actions-toolbar-base.tsx`, which owns the container, animation, "{n} selected", clear button, and Delete + confirm. Feature toolbars pass callbacks and add only their action buttons.
- Drag-select comes from `PageContent` (`components/page/Page.tsx`) via `hooks/useSelection.tsx`. Items use `useSharedSelection().getItemProps(id)` and `selectedItemClasses({ ring })` (`ring: false` for table rows). Reference: `features/projects/details/views/kanbanView/kanban-item.tsx`.
- Multi-drag goes through `wrapDragStart` / `wrapDragEnd(consumer, bulkHandler)`.
- **Every dnd-kit draggable carries `data-task-card=""`** (and handles `data-drag-handle=""`), even if not selectable — otherwise the selection rectangle appears mid-drag.

## Drag & drop

- Desktop: whole card is the drag target. Mobile: only a grip handle — split `onTouchStart` out of `listeners` onto a `<button data-drag-handle="" style={{ touchAction: "none" }}>` with `hidden pointer-coarse:flex`. Reuse `DraggableGroupCard` (`components/grouped-board/draggable-group-card.tsx`) on grouped boards, or follow `features/projects/details/views/kanbanView/kanban-item.tsx`.
- Click-to-edit inside a draggable relies on `PointerSensor` `activationConstraint: { distance: 4 }` — don't stop `onPointerDown` propagation. Do stop `onKeyDown` propagation on editables so app shortcuts don't fire.
- Always register `KeyboardSensor` (reference: `components/grouped-board/use-grouped-sortable-board.ts`).
- Add `cursor-text` to an `EditableHeader` inside a `cursor-grab` container.
- `EditableHeader`: always rendered on leaf cards; rendered only while `isEditing` on navigation cards (e.g. `features/workflows/list/workflow-card.tsx`) so clicks still navigate.

## Gotchas

- **Portalled overlays bubble through the React tree.** A dialog/menu rendered inside a clickable card fires the card's `onClick`. Render it as a sibling of the clickable element (fragment), not a descendant.
- **Task types are global** — every type is usable on every task. Pickers use `useTaskTypesQuery()`; `useProjectTaskTypesQuery(projectId)` only feeds project filters (types already in use). `features/task/properties/select-task-type.tsx` renders an "Uncategorized" group; the task types page does not.
- **Assignees:** pickers use `useAssigneesQuery()` (users ∪ task assignees); filter drawers use `useTaskFacetsQuery()` (task values only). Mutations that can introduce a new assignee invalidate `["assignees"]`.
- `features/task/task-editor-drawer.tsx` commits pending title/body edits before `onOpenChange` resets `TaskContext` on `NewTaskEditorDrawer` — preserve that ordering when touching shared editor hooks (`features/task/use-task-editor-actions.ts`).

## Do not copy

- The two `DeleteProjectDialog`s (`features/projects/delete-project-dialog.tsx` vs `features/projects/details/pageHeader/confirm-delete-project-dialog.tsx`), kanban vs list assignee pills, `features/projects/details/views/listView/list-view/list-view-task-name.tsx` (use `EditableHeader`) — consolidate instead of adding another.
- Broad optimistic cache rewrites in `queries/useTaskMutation.ts`; direct `queryClient` import from `main.tsx` in `queries/useChecklistMutation.ts`.
- Mutable entity mirrors in `contexts/`.
- `features/calendar/helpers.ts` (monolith), local color maps (`features/calendar/views/weekView/event-block.tsx`), `components/ui/responsive-modal.tsx`.
