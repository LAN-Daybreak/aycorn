import type { Stage } from "@/types/types";

export const stageDisplayName = (stage: Stage) =>
  stage.Name.trim() !== "" ? stage.Name : "Untitled stage";
