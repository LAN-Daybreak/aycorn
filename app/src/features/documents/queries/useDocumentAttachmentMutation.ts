import { useMutation } from "@tanstack/react-query";
import type { AttachmentUploadResponse } from "@/features/task/queries/useAttachmentMutation";
import { apiJson } from "@/utils/api";
import { showErrorToast } from "@/utils/error-toast";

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
    onError: (err) => showErrorToast(err, "Failed to upload image"),
  });

  return { upload };
}
