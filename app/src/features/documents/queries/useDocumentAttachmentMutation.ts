import { useMutation } from "@tanstack/react-query";
import { toast } from "sonner";
import { isUnauthorizedError } from "@/features/auth/auth-session";
import type { AttachmentUploadResponse } from "@/features/task/queries/useAttachmentMutation";
import { apiJson } from "@/utils/api";

export function useDocumentAttachmentMutation() {
  const upload = useMutation({
    mutationFn: async ({
      documentId,
      file,
    }: {
      documentId: number;
      file: File;
    }): Promise<AttachmentUploadResponse> => {
      const formData = new FormData();
      formData.append("file", file);
      return apiJson<AttachmentUploadResponse>(
        `/api/document/${documentId}/attachment`,
        {
          method: "POST",
          body: formData,
          errorMessage: "Failed to upload image",
        },
      );
    },
    onError: (err) => {
      if (isUnauthorizedError(err)) return;
      const message =
        err instanceof Error && err.message
          ? err.message
          : "Failed to upload image";
      toast.error(message);
    },
  });

  return { upload };
}
