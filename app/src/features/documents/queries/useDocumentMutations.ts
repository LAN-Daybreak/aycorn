import { useMutation, useQueryClient } from "@tanstack/react-query";
import type { Value } from "platejs";
import {
  getAuthEpoch,
  isAuthSessionCurrent,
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
import { showErrorToast } from "@/utils/error-toast";
import { bulkResultToast } from "@/utils/bulk-result-toast";

/**
 * Document mutations. Single-document writes invalidate the list of the
 * project the server returns, not `projectId`: TanStack Query swaps a pending
 * mutation's options when the hook re-renders (e.g. the drawer closing), so a
 * closure over `projectId` could point at the wrong project by then.
 */
export function useDocumentMutations(projectId: number, editorDocumentId?: number) {
  const queryClient = useQueryClient();

  const isCurrent = (context: { authEpoch: number } | undefined) =>
    context !== undefined && isAuthSessionCurrent(queryClient, context.authEpoch);

  const invalidateProjectDocs = (docProjectId: number) => {
    void queryClient.invalidateQueries({
      queryKey: documentKeys.allForProject(docProjectId),
    });
    void queryClient.invalidateQueries({
      queryKey: documentKeys.allTaskDocuments,
    });
    void queryClient.invalidateQueries({
      queryKey: documentKeys.graphForProject(docProjectId),
    });
    void queryClient.invalidateQueries({
      queryKey: documentKeys.searchForProject(docProjectId),
    });
    void queryClient.invalidateQueries({
      queryKey: documentKeys.allLinks,
    });
  };

  const storeSavedDocument = (
    doc: DocumentDetail,
    context: { authEpoch: number } | undefined,
  ) => {
    if (!isCurrent(context)) return;
    void queryClient.cancelQueries({ queryKey: documentKeys.detail(doc.id) });
    queryClient.setQueryData(documentKeys.detail(doc.id), doc);
    invalidateProjectDocs(doc.project);
  };

  const invalidateDocuments = (ids: number[]) => {
    for (const id of ids) {
      void queryClient.invalidateQueries({ queryKey: documentKeys.detail(id) });
    }
    invalidateProjectDocs(projectId);
  };

  const create = useMutation({
    onMutate: () => ({ authEpoch: getAuthEpoch() }),
    mutationFn: async (): Promise<DocumentDetail> => {
      const wire = await apiJson<WireDocument>(
        `/api/project/${projectId}/documents`,
        {
          method: "POST",
          body: {},
          errorMessage: "Failed to create document",
        },
      );
      return normalizeWireDocument(wire);
    },
    onSuccess: (doc, _, context) => storeSavedDocument(doc, context),
    onError: (err) => showErrorToast(err, "Failed to create document"),
  });

  const importFile = useMutation({
    onMutate: () => ({ authEpoch: getAuthEpoch() }),
    mutationFn: async ({
      file,
      body,
    }: {
      file: File;
      body?: Value;
    }): Promise<DocumentDetail> => {
      const formData = new FormData();
      formData.append("file", file);
      if (body && body.length > 0) {
        formData.append("body", JSON.stringify(body));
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
    onSuccess: (doc, _, context) => storeSavedDocument(doc, context),
    onError: (err) => showErrorToast(err, "Failed to import document"),
  });

  // Body and metadata PUTs both return the full document. Keep their cache
  // writes in server order even across editors or tag/outdated changes.
  const scope = editorDocumentId ? { id: `document:${editorDocumentId}` } : undefined;

  const updateMetadata = useMutation({
    mutationKey: ["updateDocument", editorDocumentId],
    scope,
    networkMode: editorDocumentId ? "always" : "online",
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
      if (wire?.id !== documentId) throw new Error("Document not saved");
      return normalizeWireDocument(wire);
    },
    onSuccess: (doc, _, context) => storeSavedDocument(doc, context),
    onError: (err) => showErrorToast(err, "Failed to update document"),
  });

  const updateBody = useMutation({
    mutationKey: ["updateDocumentBody", editorDocumentId],
    scope,
    networkMode: editorDocumentId ? "always" : "online",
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
      if (wire?.id !== documentId) throw new Error("Document not saved");
      return normalizeWireDocument(wire);
    },
    onSuccess: (doc, _, context) => storeSavedDocument(doc, context),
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
      if (!isCurrent(context)) return;
      queryClient.removeQueries({ queryKey: documentKeys.detail(documentId) });
      invalidateProjectDocs(projectId);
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
      if (!isCurrent(context)) return;
      for (const id of ids) {
        queryClient.removeQueries({ queryKey: documentKeys.detail(id) });
      }
      invalidateProjectDocs(projectId);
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
      if (!isCurrent(context)) return;
      invalidateDocuments(ids);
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
      addTagIds = [],
      removeTagIds = [],
    }: {
      ids: number[];
      addTagIds?: number[];
      removeTagIds?: number[];
    }) =>
      apiJson<BulkResult>("/api/document/bulk/tags", {
        method: "PUT",
        body: { ids, addTagIds, removeTagIds },
        errorMessage: "Failed to update document tags",
      }),
    onSuccess: (result, { ids }, context) => {
      if (!isCurrent(context)) return;
      invalidateDocuments(ids);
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
    void queryClient.invalidateQueries({
      queryKey: documentKeys.allTaskDocuments,
    });
    void queryClient.invalidateQueries({
      queryKey: documentKeys.graphForProject(projectId),
    });
    void queryClient.invalidateQueries({
      queryKey: documentKeys.searchForProject(projectId),
    });
    void queryClient.invalidateQueries({
      queryKey: documentKeys.allLinks,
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

  return { createTag, deleteTag };
}
