import { useMutation, useQueryClient } from "@tanstack/react-query";
import { toast } from "sonner";
import {
  getAuthEpoch,
  isAuthSessionCurrent,
  isUnauthorizedError,
} from "@/features/auth/auth-session";
import {
  normalizeWireDocument,
  type DocumentDetail,
  type DocumentLink,
  type DocumentLinkType,
  type WireDocument,
} from "@/features/documents/document-types";
import { documentKeys } from "@/features/documents/queries/useDocumentsQuery";
import { apiJson, apiVoid } from "@/utils/api";

const showErrorToast = (err: unknown, fallback: string) => {
  if (isUnauthorizedError(err)) return;
  const message = err instanceof Error && err.message ? err.message : fallback;
  toast.error(message);
};

export function useDocumentLinkMutations(projectId: number) {
  const queryClient = useQueryClient();

  const isCurrent = (context: { authEpoch: number } | undefined) =>
    context !== undefined &&
    isAuthSessionCurrent(queryClient, context.authEpoch);

  const invalidateGraphAndLinks = (targetProjectId: number) => {
    void queryClient.invalidateQueries({ queryKey: documentKeys.allLinks });
    void queryClient.invalidateQueries({
      queryKey: documentKeys.graphForProject(targetProjectId),
    });
    void queryClient.invalidateQueries({
      queryKey: documentKeys.searchForProject(targetProjectId),
    });
  };

  const createLink = useMutation({
    onMutate: () => ({ authEpoch: getAuthEpoch() }),
    mutationFn: ({
      fromDocumentId,
      toDocumentId,
      linkType,
      label = "",
    }: {
      fromDocumentId: number;
      toDocumentId: number;
      linkType: DocumentLinkType;
      label?: string;
    }) =>
      apiJson<DocumentLink>(`/api/document/${fromDocumentId}/links`, {
        method: "POST",
        body: { toDocumentId, linkType, label },
        errorMessage: "Failed to link documents",
      }),
    onSuccess: (_, __, context) => {
      if (!isCurrent(context)) return;
      invalidateGraphAndLinks(projectId);
    },
    onError: (err) => showErrorToast(err, "Failed to link documents"),
  });

  const deleteLink = useMutation({
    onMutate: () => ({ authEpoch: getAuthEpoch() }),
    mutationFn: (linkId: number) =>
      apiVoid(`/api/document/link/${linkId}`, {
        method: "DELETE",
        errorMessage: "Failed to unlink documents",
      }),
    onSuccess: (_, __, context) => {
      if (!isCurrent(context)) return;
      invalidateGraphAndLinks(projectId);
    },
    onError: (err) => showErrorToast(err, "Failed to unlink documents"),
  });

  const createSubDocument = useMutation({
    onMutate: () => ({ authEpoch: getAuthEpoch() }),
    mutationFn: async ({
      parentDocumentId,
      title,
      insertReference = true,
    }: {
      parentDocumentId: number;
      title?: string;
      insertReference?: boolean;
    }): Promise<DocumentDetail> => {
      const wire = await apiJson<WireDocument>(
        `/api/document/${parentDocumentId}/sub-document`,
        {
          method: "POST",
          body: { title: title ?? "", insertReference },
          errorMessage: "Failed to create sub-document",
        },
      );
      return normalizeWireDocument(wire);
    },
    onSuccess: (created, { parentDocumentId }, context) => {
      if (!isCurrent(context)) return;
      queryClient.setQueryData(documentKeys.detail(created.id), created);
      void queryClient.invalidateQueries({
        queryKey: documentKeys.detail(parentDocumentId),
      });
      void queryClient.invalidateQueries({
        queryKey: documentKeys.allForProject(created.project),
      });
      invalidateGraphAndLinks(created.project);
    },
    onError: (err) => showErrorToast(err, "Failed to create sub-document"),
  });

  const createNextDocument = useMutation({
    onMutate: () => ({ authEpoch: getAuthEpoch() }),
    mutationFn: async ({
      documentId,
      title,
      insertBetween = true,
    }: {
      documentId: number;
      title?: string;
      insertBetween?: boolean;
    }): Promise<DocumentDetail> => {
      const wire = await apiJson<WireDocument>(
        `/api/document/${documentId}/next-document`,
        {
          method: "POST",
          body: { title: title ?? "", insertBetween },
          errorMessage: "Failed to create next document in chain",
        },
      );
      return normalizeWireDocument(wire);
    },
    onSuccess: (created, _, context) => {
      if (!isCurrent(context)) return;
      queryClient.setQueryData(documentKeys.detail(created.id), created);
      void queryClient.invalidateQueries({
        queryKey: documentKeys.allForProject(created.project),
      });
      invalidateGraphAndLinks(created.project);
    },
    onError: (err) =>
      showErrorToast(err, "Failed to create next document in chain"),
  });

  return {
    createLink,
    deleteLink,
    createSubDocument,
    createNextDocument,
  };
}
