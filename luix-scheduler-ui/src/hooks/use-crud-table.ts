import { useCallback, useEffect, useMemo, useState } from "react";
import {
  type ColumnFiltersState,
  type ColumnVisibilityState,
  type RowData,
  type RowSelectionState,
  type SortingState,
  useTable,
} from "@tanstack/react-table";
import { crudTableFeatures, type CrudColumnDef } from "@luixtech/ui/table";
import { getErrorMessage } from "@luixtech/ui";
import { toast } from "sonner";

export interface UseClientCrudTableOptions<TEntity extends { id: string }> {
  columns: CrudColumnDef<TEntity, any>[];
  fetchAll: () => Promise<TEntity[]>;
  deleteEntity?: (id: string) => Promise<unknown>;
  batchDeleteEntities?: (ids: string[]) => Promise<unknown>;
  searchMatcher?: (item: TEntity, lowerKeyword: string) => boolean;
  defaultPageSize?: number;
  initialColumnVisibility?: ColumnVisibilityState;
  entityName?: string;
}

/**
 * Reusable table hook powered by @tanstack/react-table v9 + @luixtech/ui/table.
 * Matches SkyTrading's useCrudTable return contract so CrudPageLayout works out of the box.
 */
export function useClientCrudTable<TEntity extends { id: string }>({
  columns,
  fetchAll,
  deleteEntity,
  batchDeleteEntities,
  searchMatcher,
  defaultPageSize = 10,
  initialColumnVisibility,
  entityName = "Item",
}: UseClientCrudTableOptions<TEntity>) {
  const [rawData, setRawData] = useState<TEntity[]>([]);
  const [loading, setLoading] = useState(true);
  const [pageNo, setPageNo] = useState(1);
  const [pageSize, setPageSize] = useState(defaultPageSize);
  const [sorting, setSorting] = useState<SortingState>([]);
  const [columnFilters, setColumnFilters] = useState<ColumnFiltersState>([]);
  const [columnVisibility, setColumnVisibility] =
    useState<ColumnVisibilityState>(initialColumnVisibility ?? {});
  const [rowSelection, setRowSelection] = useState<RowSelectionState>({});
  const [search, setSearch] = useState("");

  const loadData = useCallback(() => {
    setLoading(true);
    fetchAll()
      .then((items) => {
        setRawData(items ?? []);
        setLoading(false);
      })
      .catch((err) => {
        toast.error(getErrorMessage(err));
        setLoading(false);
      });
  }, [fetchAll]);

  useEffect(() => {
    loadData();
  }, [loadData]);

  // Client-side search + columnFilters + sorting
  const filteredAndSorted = useMemo(() => {
    const term = search.trim().toLowerCase();
    let list = rawData;

    if (term) {
      list = list.filter((item) => {
        if (searchMatcher) return searchMatcher(item, term);
        return JSON.stringify(item).toLowerCase().includes(term);
      });
    }

    if (columnFilters.length > 0) {
      list = list.filter((item) => {
        return columnFilters.every((f) => {
          const val = (item as Record<string, unknown>)[f.id];
          if (Array.isArray(f.value) && f.value.length > 0) {
            if (Array.isArray(val)) {
              return f.value.some((v) => val.includes(v));
            }
            return f.value.includes(String(val));
          }
          if (f.value !== undefined && f.value !== null && f.value !== "") {
            return String(val) === String(f.value);
          }
          return true;
        });
      });
    }

    if (sorting.length > 0) {
      const [{ id, desc }] = sorting;
      list = [...list].sort((a, b) => {
        const av = (a as Record<string, unknown>)[id];
        const bv = (b as Record<string, unknown>)[id];
        if (av == null && bv == null) return 0;
        if (av == null) return desc ? 1 : -1;
        if (bv == null) return desc ? -1 : 1;
        const cmp = String(av).localeCompare(String(bv), undefined, {
          numeric: true,
        });
        return desc ? -cmp : cmp;
      });
    }

    return list;
  }, [rawData, search, searchMatcher, columnFilters, sorting]);

  const totalElements = filteredAndSorted.length;
  const totalPages = Math.max(1, Math.ceil(totalElements / pageSize));
  const safePageNo = Math.min(pageNo, totalPages);

  const pageData = useMemo(() => {
    const start = (safePageNo - 1) * pageSize;
    return filteredAndSorted.slice(start, start + pageSize);
  }, [filteredAndSorted, safePageNo, pageSize]);

  const handleSearchChange = (val: string) => {
    setSearch(val);
    setPageNo(1);
  };

  const handleResetFilters = () => {
    setSearch("");
    setColumnFilters([]);
    setSorting([]);
    setPageNo(1);
  };

  const handleDelete = async (id: string) => {
    if (!deleteEntity) return;
    try {
      await deleteEntity(id);
      toast.success(`${entityName} deleted`);
      loadData();
    } catch (err) {
      toast.error(getErrorMessage(err));
    }
  };

  const handleBatchDelete = async (ids: string[]) => {
    if (!batchDeleteEntities || ids.length === 0) return;
    try {
      await batchDeleteEntities(ids);
      toast.success(`Deleted ${ids.length} ${entityName.toLowerCase()}(s)`);
      setRowSelection({});
      loadData();
    } catch (err) {
      toast.error(getErrorMessage(err));
    }
  };

  const isFiltered =
    search.length > 0 || columnFilters.length > 0 || sorting.length > 0;

  const table = useTable({
    features: crudTableFeatures,
    data: pageData as Array<TEntity & RowData>,
    columns,
    getRowId: (row) => (row as TEntity).id,
    state: {
      sorting,
      columnVisibility,
      rowSelection,
      columnFilters,
      globalFilter: search,
      pagination: {
        pageIndex: safePageNo - 1,
        pageSize,
      },
    },
    onPaginationChange: (updater) => {
      if (typeof updater === "function") {
        const next = updater({ pageIndex: safePageNo - 1, pageSize });
        setPageNo(next.pageIndex + 1);
        setPageSize(next.pageSize);
      } else {
        setPageNo(updater.pageIndex + 1);
        setPageSize(updater.pageSize);
      }
    },
    onGlobalFilterChange: handleSearchChange,
    enableRowSelection: true,
    onRowSelectionChange: setRowSelection,
    onSortingChange: setSorting,
    onColumnFiltersChange: (updater) => {
      setColumnFilters(updater);
      setPageNo(1);
    },
    onColumnVisibilityChange: setColumnVisibility,
    manualPagination: true,
    manualFiltering: true,
    manualSorting: true,
    autoResetPageIndex: false,
    pageCount: totalPages,
  });

  return {
    table,
    data: pageData,
    rawData,
    loading,
    pagination: {
      pageNo: safePageNo,
      pageSize,
      totalPages,
      totalElements,
      setPageNo,
      setPageSize: (size: number) => {
        setPageSize(size);
        setPageNo(1);
      },
    },
    filters: {
      search,
      setSearch: handleSearchChange,
      isFiltered,
      resetFilters: handleResetFilters,
      handleSearchSubmit: handleSearchChange,
    },
    handlers: {
      handleRefresh: loadData,
      handleDelete,
      handleBatchDelete,
      clearSelection: () => setRowSelection({}),
    },
  };
}
