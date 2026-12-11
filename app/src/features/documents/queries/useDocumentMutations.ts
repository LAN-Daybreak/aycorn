import { useMutation, useQueryClient } from "@tanstack/react-query";
import type { Value } from "platejs";
import { toast } from "sonner";
import {
  getAuthEpoch,
  isAuthSessionCurrent,
  isUnauthorizedError,
} from "@/features/auth/auth-session";
import {
  normalizeWireDocument,
  type DocumentDetail,
  type DocumentTag,
  type WireDocument,
} from "@/features/documents/document-types";
import { documentKeys } from "@/features/documents/queries/useDocumentsQuery";
import type { BulkResult } from "@/types/types";
import { apiJson, apiVoid } from "@/utils/api";
import { bulkResultToast } from "@/utils/bulk-result-toast";

const showErrorToast = (err: unknown, fallback: string) => {
  if (isUnauthorizedError(err)) return;
  const message = err instanceof Error && err.message ? err.message : fallback;
  toast.error(message);
};

export function useDocumentMutations(projectId: number) {
  const queryClient = useQueryClient();

  const invalidateProjectDocs = (authEpoch: number | undefined, docId?: number) => {
    if (
      authEpoch === undefined ||
      !isAuthSessionCurrent(queryClient, authEpoch)
    ) {
      return;
    }
    void queryClient.invalidateQueries({
      queryKey: documentKeys.allForProject(projectId),
    });
    if (docId && docId > 0) {
      void queryClient.invalidateQueries({
        queryKey: documentKeys.detail(docId),
      });
    }
  };

  const create = useMutation({
    onMutate: () => ({ authEpoch: getAuthEpoch() }),
    mutationFn: async (input?: {
      title?: string;
      body?: Value;
      markdown?: string;
      tagIds?: number[];
    }): Promise<DocumentDetail> => {
      const wire = await apiJson<WireDocument>(
        `/api/project/${projectId}/documents`,
        {
          method: "POST",
          body: input ?? {},
          errorMessage: "Failed to create document",
        },
      );
      return normalizeWireDocument(wire);
    },
    onSuccess: (doc, _, context) => {
      if (!context || !isAuthSessionCurrent(queryClient, context.authEpoch)) {
        return;
      }
      queryClient.setQueryData(documentKeys.detail(doc.id), doc);
      invalidateProjectDocs(context.authEpoch, doc.id);
    },
    onError: (err) => showErrorToast(err, "Failed to create document"),
  });

  const importFile = useMutation({
    onMutate: () => ({ authEpoch: getAuthEpoch() }),
    mutationFn: async ({
      file,
      body,
      title,
      tagIds,
    }: {
      file: File;
      body?: Value;
      title?: string;
      tagIds?: number[];
    }): Promise<DocumentDetail> => {
      const formData = new FormData();
      formData.append("file", file);
      if (body && body.length > 0) {
        formData.append("body", JSON.stringify(body));
      }
      if (title) {
        formData.append("title", title);
      }
      if (tagIds && tagIds.length > 0) {
        formData.append("tagIds", JSON.stringify(tagIds));
      }
      const wire = await apiJson<WireDocument>(
        `/api/project/${projectId}/documents/import`,
        {
          method: "POST",
          body: formData,
          errorMessage: `Failed to import "${file.name}"`,
        },
      );
      return normalizeWireDocument(wire);
    },
    onSuccess: (doc, _, context) => {
      if (!context || !isAuthSessionCurrent(queryClient, context.authEpoch)) {
        return;
      }
      queryClient.setQueryData(documentKeys.detail(doc.id), doc);
      invalidateProjectDocs(context.authEpoch, doc.id);
    },
    onError: (err) => showErrorToast(err, "Failed to import document"),
  });

  const updateMetadata = useMutation({
    onMutate: () => ({ authEpoch: getAuthEpoch() }),
    mutationFn: async ({
      documentId,
      title,
      isOutdated,
      tagIds,
    }: {
      documentId: number;
      title?: string;
      isOutdated?: boolean;
      tagIds?: number[];
    }): Promise<DocumentDetail> => {
      const payload: Record<string, unknown> = {};
      if (title !== undefined) payload.title = title;
      if (isOutdated !== undefined) payload.isOutdated = isOutdated;
      if (tagIds !== undefined) payload.tagIds = tagIds;
      const wire = await apiJson<WireDocument>(`/api/document/${documentId}`, {
        method: "PUT",
        body: payload,
        errorMessage: "Failed to update document",
      });
      return normalizeWireDocument(wire);
    },
    onSuccess: (doc, _, context) => {
      if (!context || !isAuthSessionCurrent(queryClient, context.authEpoch)) {
        return;
      }
      queryClient.setQueryData(documentKeys.detail(doc.id), doc);
      invalidateProjectDocs(context.authEpoch, doc.id);
    },
    onError: (err) => showErrorToast(err, "Failed to update document"),
  });

  const updateBody = useMutation({
    onMutate: () => ({ authEpoch: getAuthEpoch() }),
    mutationFn: async ({
      documentId,
      body,
      markdown,
    }: {
      documentId: number;
      body: Value;
      markdown: string;
    }): Promise<DocumentDetail> => {
      const wire = await apiJson<WireDocument>(
        `/api/document/${documentId}/body`,
        {
          method: "PUT",
          body: { body, markdown },
          errorMessage: "Failed to save document",
        },
      );
      return normalizeWireDocument(wire);
    },
    onSuccess: (doc, _, context) => {
      if (!context || !isAuthSessionCurrent(queryClient, context.authEpoch)) {
        return;
      }
      queryClient.setQueryData(documentKeys.detail(doc.id), doc);
      void queryClient.invalidateQueries({
        queryKey: documentKeys.allForProject(projectId),
      });
    },
    onError: (err) => showErrorToast(err, "Failed to save document"),
  });

  const deleteDocument = useMutation({
    onMutate: () => ({ authEpoch: getAuthEpoch() }),
    mutationFn: (documentId: number) =>
      apiVoid(`/api/document/${documentId}`, {
        method: "DELETE",
        errorMessage: "Failed to delete document",
      }),
    onSuccess: (_, documentId, context) => {
      if (!context || !isAuthSessionCurrent(queryClient, context.authEpoch)) {
        return;
      }
      queryClient.removeQueries({ queryKey: documentKeys.detail(documentId) });
      invalidateProjectDocs(context.authEpoch);
    },
    onError: (err) => showErrorToast(err, "Failed to delete document"),
  });

  const bulkDelete = useMutation({
    onMutate: () => ({ authEpoch: getAuthEpoch() }),
    mutationFn: (ids: number[]) =>
      apiJson<BulkResult>("/api/document/bulk/delete", {
        method: "POST",
        body: { ids },
        errorMessage: "Failed to delete documents",
      }),
    onSuccess: (result, ids, context) => {
      if (!context || !isAuthSessionCurrent(queryClient, context.authEpoch)) {
        return;
      }
      for (const id of ids) {
        queryClient.removeQueries({ queryKey: documentKeys.detail(id) });
      }
      invalidateProjectDocs(context.authEpoch);
      bulkResultToast(
        result,
        `Deleted ${result.success} document${result.success === 1 ? "" : "s"}.`,
      );
    },
    onError: (err) => showErrorToast(err, "Failed to delete documents"),
  });

  const bulkSetOutdated = useMutation({
    onMutate: () => ({ authEpoch: getAuthEpoch() }),
    mutationFn: ({ ids, isOutdated }: { ids: number[]; isOutdated: boolean }) =>
      apiJson<BulkResult>("/api/document/bulk/outdated", {
        method: "PUT",
        body: { ids, isOutdated },
        errorMessage: "Failed to update documents",
      }),
    onSuccess: (result, { ids, isOutdated }, context) => {
      if (!context || !isAuthSessionCurrent(queryClient, context.authEpoch)) {
        return;
      }
      for (const id of ids) {
        void queryClient.invalidateQueries({
          queryKey: documentKeys.detail(id),
        });
      }
      invalidateProjectDocs(context.authEpoch);
      bulkResultToast(
        result,
        `Marked ${result.success} document${result.success === 1 ? "" : "s"} as ${isOutdated ? "outdated" : "current"}.`,
      );
    },
    onError: (err) => showErrorToast(err, "Failed to update documents"),
  });

  const bulkUpdateTags = useMutation({
    onMutate: () => ({ authEpoch: getAuthEpoch() }),
    mutationFn: ({
      ids,
      addTagIds,
      removeTagIds,
    }: {
      ids: number[];
      addTagIds?: number[];
      removeTagIds?: number[];
    }) =>
      apiJson<BulkResult>("/api/document/bulk/tags", {
        method: "PUT",
        body: {
          ids,
          addTagIds: addTagIds ?? [],
          removeTagIds: removeTagIds ?? [],
        },
        errorMessage: "Failed to update document tags",
      }),
    onSuccess: (result, { ids }, context) => {
      if (!context || !isAuthSessionCurrent(queryClient, context.authEpoch)) {
        return;
      }
      for (const id of ids) {
        void queryClient.invalidateQueries({
          queryKey: documentKeys.detail(id),
        });
      }
      invalidateProjectDocs(context.authEpoch);
      bulkResultToast(
        result,
        `Updated tags on ${result.success} document${result.success === 1 ? "" : "s"}.`,
      );
    },
    onError: (err) => showErrorToast(err, "Failed to update document tags"),
  });

  return {
    create,
    importFile,
    updateMetadata,
    updateBody,
    deleteDocument,
    bulkDelete,
    bulkSetOutdated,
    bulkUpdateTags,
  };
}

export function useDocumentTagMutations(projectId: number) {
  const queryClient = useQueryClient();

  const invalidateTagsAndDocs = (authEpoch: number | undefined) => {
    if (
      authEpoch === undefined ||
      !isAuthSessionCurrent(queryClient, authEpoch)
    ) {
      return;
    }
    void queryClient.invalidateQueries({
      queryKey: documentKeys.tags(projectId),
    });
    void queryClient.invalidateQueries({
      queryKey: documentKeys.allForProject(projectId),
    });
    void queryClient.invalidateQueries({
      queryKey: ["document"],
    });
  };

  const createTag = useMutation({
    onMutate: () => ({ authEpoch: getAuthEpoch() }),
    mutationFn: ({ name, color }: { name: string; color: string }) =>
      apiJson<DocumentTag>(`/api/project/${projectId}/document-tags`, {
        method: "POST",
        body: { name, color },
        errorMessage: "Failed to create tag",
      }),
    onSuccess: (_, __, context) => {
      invalidateTagsAndDocs(context?.authEpoch);
    },
    onError: (err) => showErrorToast(err, "Failed to create tag"),
  });

  const updateTag = useMutation({
    onMutate: () => ({ authEpoch: getAuthEpoch() }),
    mutationFn: ({
      tagId,
      name,
      color,
    }: {
      tagId: number;
      name: string;
      color: string;
    }) =>
      apiJson<DocumentTag>(`/api/document-tag/${tagId}`, {
        method: "PUT",
        body: { name, color },
        errorMessage: "Failed to update tag",
      }),
    onSuccess: (_, __, context) => {
      invalidateTagsAndDocs(context?.authEpoch);
    },
    onError: (err) => showErrorToast(err, "Failed to update tag"),
  });

  const deleteTag = useMutation({
    onMutate: () => ({ authEpoch: getAuthEpoch() }),
    mutationFn: (tagId: number) =>
      apiVoid(`/api/document-tag/${tagId}`, {
        method: "DELETE",
        errorMessage: "Failed to delete tag",
      }),
    onSuccess: (_, __, context) => {
      invalidateTagsAndDocs(context?.authEpoch);
    },
    onError: (err) => showErrorToast(err, "Failed to delete tag"),
  });

  return { createTag, updateTag, deleteTag };
}
