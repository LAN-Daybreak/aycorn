import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { apiArray, apiJson } from "@/utils/api";

export function useOrderedGroupQuery<T>(queryKey: string, endpoint: string) {
  return useQuery<T[]>({
    queryKey: [queryKey],
    queryFn: () => apiArray<T>(endpoint),
  });
}

export function useOrderedGroupMutation<T>(
  endpoint: string,
  transferField: string,
  invalidateKeys: string[],
) {
  const queryClient = useQueryClient();
  const onSuccess = () => {
    for (const key of invalidateKeys) {
      queryClient.invalidateQueries({ queryKey: [key] });
    }
  };

  const create = useMutation({
    mutationFn: () => apiJson<T>(endpoint, { method: "POST" }),
    onSuccess,
  });

  const update = useMutation({
    mutationFn: ({ id, name }: { id: number; name: string }) =>
      apiJson<boolean>(`${endpoint}/${id}`, { method: "PUT", body: { name } }),
    onSuccess,
  });

  const remove = useMutation({
    mutationFn: ({ id, transferId }: { id: number; transferId?: number }) =>
      apiJson<boolean>(`${endpoint}/${id}`, {
        method: "DELETE",
        body: { [transferField]: transferId },
      }),
    onSuccess,
  });

  const reorder = useMutation({
    mutationFn: (ids: number[]) =>
      apiJson<boolean>(`${endpoint}/reorder`, { method: "PUT", body: { ids } }),
    onSuccess,
  });

  return { create, update, remove, reorder };
}
