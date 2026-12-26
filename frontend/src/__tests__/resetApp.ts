import { resetResultGridArrivalForTests } from "@/components/workbench/ResultGrid";
import { useDotMatrixStore } from "@/lib/dotmatrix/config";
import { resetDotMatrixEngineForTests } from "@/lib/dotmatrix/engine";
import { resetStoreForTests } from "@/store";

export function resetAppForTests(): void {
  resetDotMatrixEngineForTests();
  resetResultGridArrivalForTests();
  useDotMatrixStore.getState().resetAll();
  if (window.location.hash.startsWith("#tulai?")) {
    window.history.replaceState(null, "", window.location.pathname + window.location.search);
  }
  resetStoreForTests();
}
