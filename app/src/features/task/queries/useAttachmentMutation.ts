import { useMutation } from "@tanstack/react-query";
import { apiJson } from "@/utils/api";
import { showErrorToast } from "@/utils/error-toast";

export type AttachmentUploadResponse = {
  id: number;
  url: string;
};

export const ACCEPTED_IMAGE_MIME_TYPES = [
  "image/png",
  "image/jpeg",
  "image/gif",
  "image/webp",
] as const;

export const ACCEPTED_IMAGE_ACCEPT = ACCEPTED_IMAGE_MIME_TYPES.join(",");
export const MAX_ATTACHMENT_BYTES = 10 * 1024 * 1024; // 10 MiB

export function useAttachmentMutation() {
  const upload = useMutation({
    mutationFn: async ({
      taskId,
      file,
    }: {
      taskId: number;
      file: File;
    }): Promise<AttachmentUploadResponse> => {
      const formData = new FormData();
      formData.append("file", file);
      return apiJson<AttachmentUploadResponse>(
        `/api/task/${taskId}/attachment`,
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
