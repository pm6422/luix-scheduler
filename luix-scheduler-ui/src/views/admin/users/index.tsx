import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import {
  Button,
  Checkbox,
  ConfirmDialog,
  DropdownMenu,
  DropdownMenuCheckboxItem,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuSub,
  DropdownMenuSubContent,
  DropdownMenuSubTrigger,
  DropdownMenuTrigger,
  getErrorMessage,
} from "@luixtech/ui";
import {
  CrudPageLayout,
  DataTableColumnHeader,
  DataTableFacetedFilter,
  type CrudColumnDef,
} from "@luixtech/ui/table";
import {
  MenuDotsIcon as MenuDotsBoldDuotone,
  ShieldCheckIcon as ShieldCheckBoldDuotone,
  TrashBin2Icon as TrashBin2BoldDuotone,
  UserIcon as UserBoldDuotone,
} from "@solar-icons/react/bold-duotone";
import { toast } from "sonner";
import { StatusBadge } from "@/components/status-badge";
import { usersApi, type RoleOption, type UserSummary } from "@/lib/api";
import { useAuth } from "@/lib/auth-context";
import { useClientCrudTable } from "@/hooks/use-crud-table";

/** Shown while roles come from the identity provider: deleting lifts a block, because the next sign-in creates the account again. */
const DELETE_NOTE =
  "This only removes the local record. A user who still has a role in the identity provider gets a new, enabled account at the next sign-in. To block access, disable the account instead.";

export function UserManagement() {
  const { user: currentUser, rolesManaged, formatTime } = useAuth();
  const [availableRoles, setAvailableRoles] = useState<RoleOption[]>([]);
  const [singleRole, setSingleRole] = useState(true);

  useEffect(() => {
    usersApi
      .availableRoles()
      .then((res) => {
        setAvailableRoles(res.roles);
        setSingleRole(res.singleRole);
      })
      .catch(() => {
        // Fallback silently if roles endpoint is temporarily unavailable
      });
  }, []);

  const toggleUserStatus = useCallback(
    async (target: UserSummary, reload: () => void) => {
      try {
        await usersApi.update(target.id, { enabled: !target.enabled });
        reload();
        toast.success(`User ${target.name} status updated`);
      } catch (err) {
        toast.error(getErrorMessage(err));
      }
    },
    [],
  );

  const assignRole = useCallback(
    async (target: UserSummary, roleId: string, reload: () => void) => {
      try {
        if (singleRole) {
          await usersApi.update(target.id, { roleIds: [roleId] });
        } else {
          const current = target.roleIds || [];
          const next = current.includes(roleId)
            ? current.filter((r) => r !== roleId)
            : [...current, roleId];
          if (next.length === 0) {
            toast.warning("User must have at least one role");
            return;
          }
          await usersApi.update(target.id, { roleIds: next });
        }
        reload();
        toast.success(`Role updated for ${target.name}`);
      } catch (err) {
        toast.error(getErrorMessage(err));
      }
    },
    [singleRole],
  );

  const onRefreshRef = useRef<() => void>(() => {});
  const onDeleteRef = useRef<(id: string) => Promise<void>>(async () => {});

  const getRowGuards = useCallback(
    (rows: UserSummary[], u: UserSummary) => {
      const isSelf = currentUser?.id === u.id;
      const isOnlyUser = rows.length <= 1;
      const enabledAdminCount = rows.filter(
        (r) => r.enabled && (r.roleIds || []).includes("ROLE_ADMIN"),
      ).length;
      const isLastEnabledAdmin =
        u.enabled &&
        (u.roleIds || []).includes("ROLE_ADMIN") &&
        enabledAdminCount <= 1;
      const cannotDisableOrDelete = isSelf || isOnlyUser || isLastEnabledAdmin;
      return { isSelf, isOnlyUser, isLastEnabledAdmin, cannotDisableOrDelete };
    },
    [currentUser?.id],
  );

  const columns = useMemo<CrudColumnDef<UserSummary>[]>(
    () => [
      {
        id: "select",
        header: ({ table }) => {
          const allUsers = table.getCoreRowModel().rows.map((r) => r.original);
          const selectableRows = table
            .getRowModel()
            .rows.filter(
              (r) => !getRowGuards(allUsers, r.original).cannotDisableOrDelete,
            );
          const allSelected =
            selectableRows.length > 0 &&
            selectableRows.every((r) => r.getIsSelected());
          const someSelected =
            selectableRows.some((r) => r.getIsSelected()) && !allSelected;
          return (
            <Checkbox
              checked={allSelected || (someSelected && "indeterminate")}
              disabled={selectableRows.length === 0}
              onCheckedChange={(value) => {
                selectableRows.forEach((r) => r.toggleSelected(!!value));
              }}
              aria-label="Select all"
              className="translate-y-[2px]"
            />
          );
        },
        cell: ({ row, table }) => {
          const allUsers = table.getCoreRowModel().rows.map((r) => r.original);
          const { cannotDisableOrDelete } = getRowGuards(allUsers, row.original);
          return (
            <Checkbox
              checked={row.getIsSelected()}
              disabled={cannotDisableOrDelete}
              onCheckedChange={(value) => row.toggleSelected(!!value)}
              aria-label="Select row"
              className="translate-y-[2px]"
            />
          );
        },
        enableSorting: false,
        enableHiding: false,
      },
      {
        accessorKey: "username",
        header: ({ column }) => (
          <DataTableColumnHeader column={column} title="User Info" />
        ),
        cell: ({ row }) => {
          const u = row.original;
          const isSelf = currentUser?.id === u.id;
          return (
            <div className="flex items-center gap-3 min-w-[180px]">
              <div className="p-[1.5px] rounded-full bg-[conic-gradient(from_45deg,#4285f4_0deg_90deg,#ea4335_90deg_180deg,#fbbc05_180deg_270deg,#34a853_270deg_360deg)] shadow-sm shrink-0">
                <div className="size-7.5 rounded-full border border-background bg-background flex items-center justify-center overflow-hidden">
                  {u.picture ? (
                    <img
                      src={u.picture}
                      alt=""
                      referrerPolicy="no-referrer"
                      className="w-full h-full object-cover"
                    />
                  ) : (
                    <UserBoldDuotone
                      size={15}
                      className="text-muted-foreground/60"
                    />
                  )}
                </div>
              </div>
              <div className="flex flex-col min-w-0">
                <div className="flex items-center gap-1.5">
                  <span className="font-semibold text-sm truncate">
                    {u.name}
                  </span>
                  {isSelf && <StatusBadge tone="blue">You</StatusBadge>}
                </div>
                <span className="text-xs text-muted-foreground truncate">
                  {u.email}
                </span>
              </div>
            </div>
          );
        },
      },
      {
        accessorKey: "roleIds",
        header: ({ column }) => (
          <DataTableColumnHeader column={column} title="Roles" />
        ),
        cell: ({ row }) => (
          <div className="flex flex-wrap gap-1">
            {row.original.roleIds
              // The names used by the identity provider are stored as well.
              ?.filter((role) => role.startsWith("ROLE_"))
              .map((role) => (
                <StatusBadge key={role} tone="neutral">
                  {role.replace("ROLE_", "")}
                </StatusBadge>
              ))}
          </div>
        ),
      },
      {
        accessorKey: "lastSignInAt",
        header: ({ column }) => (
          <DataTableColumnHeader column={column} title="Last Login" />
        ),
        cell: ({ row }) => (
          <div className="w-[140px] text-xs text-muted-foreground tabular-nums">
            {formatTime(row.original.lastSignInAt)}
          </div>
        ),
      },
      {
        accessorKey: "createdAt",
        header: ({ column }) => (
          <DataTableColumnHeader column={column} title="Created At" />
        ),
        cell: ({ row }) => (
          <div className="w-[140px] text-xs text-muted-foreground tabular-nums">
            {formatTime(row.original.createdAt)}
          </div>
        ),
      },
      {
        accessorKey: "enabled",
        header: ({ column }) => (
          <DataTableColumnHeader column={column} title="Status" />
        ),
        cell: ({ row, table }) => {
          const u = row.original;
          const allUsers = table.getCoreRowModel().rows.map((r) => r.original);
          const { cannotDisableOrDelete } = getRowGuards(allUsers, u);
          const lockToggle = u.enabled && cannotDisableOrDelete;
          const badge = (
            <StatusBadge
              tone={u.enabled ? "emerald" : "rose"}
              className={`transition-all duration-300 ${
                lockToggle ? "opacity-75 cursor-default" : "cursor-pointer"
              }`}
            >
              {u.enabled ? "Enabled" : "Disabled"}
            </StatusBadge>
          );
          if (lockToggle) return badge;
          return (
            <ConfirmDialog
              title={u.enabled ? "Disable Account" : "Enable Account"}
              message={`Are you sure you want to ${
                u.enabled ? "disable" : "enable"
              } ${u.name}'s account?`}
              onClickYes={() => toggleUserStatus(u, () => onRefreshRef.current())}
              variant={u.enabled ? "warning" : "success"}
              confirmText={u.enabled ? "Disable" : "Enable"}
            >
              {badge}
            </ConfirmDialog>
          );
        },
      },
      {
        id: "actions",
        header: () => (
          <div className="text-right pr-2 text-xs font-medium text-muted-foreground">
            Actions
          </div>
        ),
        cell: ({ row, table }) => {
          const u = row.original;
          const allUsers = table.getCoreRowModel().rows.map((r) => r.original);
          const { isSelf, cannotDisableOrDelete } = getRowGuards(allUsers, u);
          if (isSelf || (rolesManaged && cannotDisableOrDelete)) return null;
          return (
            <div className="text-right pr-2 flex justify-end">
              <DropdownMenu>
                <DropdownMenuTrigger asChild>
                  <Button variant="ghost" className="h-8 w-8 p-0">
                    <MenuDotsBoldDuotone size={16} />
                  </Button>
                </DropdownMenuTrigger>
                <DropdownMenuContent align="end">
                  {!rolesManaged && (
                    <DropdownMenuSub>
                      <DropdownMenuSubTrigger className="gap-2 text-xs">
                        <ShieldCheckBoldDuotone size={14} /> Assign Roles
                      </DropdownMenuSubTrigger>
                      <DropdownMenuSubContent>
                        {availableRoles.map((role) => {
                          const hasRole = u.roleIds?.includes(role.id);
                          return (
                            <DropdownMenuCheckboxItem
                              key={role.id}
                              checked={hasRole}
                              onCheckedChange={() =>
                                void assignRole(u, role.id, () =>
                                  onRefreshRef.current(),
                                )
                              }
                            >
                              {role.name}
                            </DropdownMenuCheckboxItem>
                          );
                        })}
                      </DropdownMenuSubContent>
                    </DropdownMenuSub>
                  )}
                  {!cannotDisableOrDelete && (
                    <>
                      {!rolesManaged && <DropdownMenuSeparator />}
                      <ConfirmDialog
                        title="Delete User"
                        message={
                          <>
                            Are you sure you want to delete user {u.name}?
                            {rolesManaged && (
                              <span className="mt-2 block">{DELETE_NOTE}</span>
                            )}
                          </>
                        }
                        onClickYes={() => onDeleteRef.current(u.id)}
                        variant="destructive"
                        confirmText="Delete"
                      >
                        <DropdownMenuItem
                          onSelect={(e) => e.preventDefault()}
                          className="text-destructive focus:text-destructive gap-2 text-xs"
                        >
                          <TrashBin2BoldDuotone size={14} /> Delete User
                        </DropdownMenuItem>
                      </ConfirmDialog>
                    </>
                  )}
                </DropdownMenuContent>
              </DropdownMenu>
            </div>
          );
        },
      },
    ],
    [
      assignRole,
      availableRoles,
      currentUser?.id,
      formatTime,
      getRowGuards,
      rolesManaged,
      toggleUserStatus,
    ],
  );

  const fetchUsers = useCallback(() => usersApi.list(), []);
  const searchMatcher = useCallback(
    (u: UserSummary, term: string) =>
      (u.name || "").toLowerCase().includes(term) ||
      (u.email || "").toLowerCase().includes(term),
    [],
  );

  const { table, loading, pagination, filters, handlers } =
    useClientCrudTable<UserSummary>({
      columns,
      fetchAll: fetchUsers,
      deleteEntity: (id) => usersApi.delete(id),
      batchDeleteEntities: async (ids) => {
        const eligible = ids.filter((id) => id !== currentUser?.id);
        if (eligible.length > 0) {
          await usersApi.batchDelete(eligible);
        }
      },
      searchMatcher,
      entityName: "User",
    });

  onRefreshRef.current = handlers.handleRefresh;
  onDeleteRef.current = handlers.handleDelete;

  const handleBatchUpdateStatus = async (
    selectedIds: string[],
    enabled: boolean,
  ) => {
    try {
      const eligible = selectedIds.filter((id) => id !== currentUser?.id);
      if (eligible.length === 0) return;
      const res = await usersApi.batchUpdateStatus(eligible, enabled);
      toast.success(`Updated status for ${res.affectedCount} user(s)`);
      handlers.clearSelection();
      handlers.handleRefresh();
    } catch (err) {
      toast.error(getErrorMessage(err));
    }
  };

  return (
    <CrudPageLayout
      title="User Management"
      description={
        rolesManaged
          ? "Roles come from the identity provider and are updated at each sign-in. Accounts can be disabled here."
          : "Manage synchronized user accounts, administrative privileges, and local access status."
      }
      entityName="User"
      table={table}
      loading={loading}
      pagination={pagination}
      filters={filters}
      filterPopover={(tbl) => (
        <>
          {tbl.getColumn("roleIds") && availableRoles.length > 0 && (
            <DataTableFacetedFilter
              column={tbl.getColumn("roleIds")}
              title="Role"
              options={availableRoles.map((role) => ({
                label: role.label,
                value: role.id,
              }))}
            />
          )}
          {tbl.getColumn("enabled") && (
            <DataTableFacetedFilter
              column={tbl.getColumn("enabled")}
              title="Status"
              options={[
                { label: "Enabled", value: "true" },
                { label: "Disabled", value: "false" },
              ]}
            />
          )}
        </>
      )}
      onRefresh={handlers.handleRefresh}
      onBatchDelete={rolesManaged ? undefined : handlers.handleBatchDelete}
      customBatchActions={
        rolesManaged
          ? (ids, clearSelection) => (
              <ConfirmDialog
                title="Delete Selected Users"
                message={
                  <>
                    Are you sure you want to delete {ids.length} selected
                    user(s)?
                    <span className="mt-2 block">{DELETE_NOTE}</span>
                  </>
                }
                onClickYes={async () => {
                  await handlers.handleBatchDelete(ids);
                  clearSelection();
                }}
                variant="destructive"
                confirmText="Delete"
              >
                <Button
                  type="button"
                  variant="destructive"
                  size="sm"
                  className="h-8 gap-1.5 rounded-lg px-2.5 text-xs font-semibold"
                >
                  <TrashBin2BoldDuotone size={15} />
                  <span className="tabular-nums">Delete ({ids.length})</span>
                </Button>
              </ConfirmDialog>
            )
          : undefined
      }
      onBatchUpdateStatus={handleBatchUpdateStatus}
      statusOptions={{
        enableLabel: "Enable",
        disableLabel: "Disable",
      }}
    />
  );
}
