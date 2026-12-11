import { createContext, useContext } from "react";

export type EditorDocumentSectionPickerContextValue = {
  hasDocumentLinkPicker: boolean;
  openDocumentSectionPicker: () => void;
};

export const EditorDocumentSectionPickerContext =
  createContext<EditorDocumentSectionPickerContextValue>({
    hasDocumentLinkPicker: false,
    openDocumentSectionPicker: () => {},
  });

export const useEditorDocumentSectionPicker = () =>
  useContext(EditorDocumentSectionPickerContext);
