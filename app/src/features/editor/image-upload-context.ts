import { createContext, useContext } from "react";

export type EditorImageUploadContextValue = {
  hasImageUpload: boolean;
  openImagePicker: () => void;
};

export const EditorImageUploadContext =
  createContext<EditorImageUploadContextValue>({
    hasImageUpload: false,
    openImagePicker: () => {},
  });

export const useEditorImageUpload = () => useContext(EditorImageUploadContext);
