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
  type DocumentSummary,
  type WireDocument,
} from "@/features/documents/document-types";
import { documentKeys } from "@/features/documents/queries/useDocumentsQuery";
import { apiJson, apiVoid } from "@/utils/api";

const showErrorToast = (err: unknown, fallback: string) => {
  if (isUnauthorizedError(err)) return;
  const message = err instanceof Error && err.message ? err.message : fallback;
  toast.error(message);
};

export function useTaskDocumentMutations(projectId?: number) {
  const queryClient = useQueryClient();

  const isCurrent = (context: { authEpoch: number } | undefined) =>
    context !== undefined && isAuthSessionCurrent(queryClient, context.authEpoch);

  const invalidateLinkTargets = (
    taskId: number,
    documentId: number,
    docProjectId?: number,
  ) => {
    void queryClient.invalidateQueries({
      queryKey: documentKeys.taskDocuments(taskId),
    });
    void queryClient.invalidateQueries({
      queryKey: documentKeys.detail(documentId),
    });
    const resolvedProjectId = docProjectId ?? projectId;
    if (resolvedProjectId && resolvedProjectId > 0) {
      void queryClient.invalidateQueries({
        queryKey: documentKeys.allForProject(resolvedProjectId),
      });
      void queryClient.invalidateQueries({
        queryKey: documentKeys.graphForProject(resolvedProjectId),
      });
      void queryClient.invalidateQueries({
        queryKey: documentKeys.searchForProject(resolvedProjectId),
      });
    } else {
      void queryClient.invalidateQueries({ queryKey: documentKeys.all });
      void queryClient.invalidateQueries({ queryKey: documentKeys.allGraphs });
      void queryClient.invalidateQueries({ queryKey: documentKeys.allSearch });
    }
    void queryClient.invalidateQueries({ queryKey: documentKeys.allLinks });
  };

  const linkDocument = useMutation({
    onMutate: () => ({ authEpoch: getAuthEpoch() }),
    mutationFn: ({
      taskId,
      documentId,
    }: {
      taskId: number;
      documentId: number;
    }) =>
      apiJson<DocumentSummary>(`/api/task/${taskId}/documents`, {
        method: "POST",
        body: { documentId },
        errorMessage: "Failed to link document",
      }),
    onSuccess: (summary, { taskId, documentId }, context) => {
      if (!isCurrent(context)) return;
      invalidateLinkTargets(taskId, documentId, summary.project);
    },
    onError: (err) => showErrorToast(err, "Failed to link document"),
  });

  const unlinkDocument = useMutation({
    onMutate: () => ({ authEpoch: getAuthEpoch() }),
    mutationFn: ({
      taskId,
      documentId,
    }: {
      taskId: number;
      documentId: number;
    }) =>
      apiVoid(`/api/task/${taskId}/documents/${documentId}`, {
        method: "DELETE",
        errorMessage: "Failed to unlink document",
      }),
    onSuccess: (_, { taskId, documentId }, context) => {
      if (!isCurrent(context)) return;
      invalidateLinkTargets(taskId, documentId);
    },
    onError: (err) => showErrorToast(err, "Failed to unlink document"),
  });

  const importForTask = useMutation({
    onMutate: () => ({ authEpoch: getAuthEpoch() }),
    mutationFn: async ({
      taskId,
      file,
      body,
    }: {
      taskId: number;
      file: File;
      body?: Value;
    }): Promise<DocumentDetail> => {
      const formData = new FormData();
      formData.append("file", file);
      if (body && body.length > 0) {
        formData.append("body", JSON.stringify(body));
      }
      const wire = await apiJson<WireDocument>(
        `/api/task/${taskId}/documents/import`,
        {
          method: "POST",
          body: formData,
          errorMessage: `Failed to import "${file.name}"`,
        },
      );
      return normalizeWireDocument(wire);
    },
    onSuccess: (doc, { taskId }, context) => {
      if (!isCurrent(context)) return;
      queryClient.setQueryData(documentKeys.detail(doc.id), doc);
      invalidateLinkTargets(taskId, doc.id, doc.project);
    },
    onError: (err) => showErrorToast(err, "Failed to import document"),
  });

  return { linkDocument, unlinkDocument, importForTask };
}
