import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { BrowserRouter } from "react-router-dom";
import { ThemeProvider, Toaster, TooltipProvider } from "@luixtech/ui";
import { IconContext } from "@phosphor-icons/react";
import { App } from "./app";
import "./main.css";

const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      staleTime: 15_000,
      retry: 1,
      refetchOnWindowFocus: false,
    },
  },
});

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <QueryClientProvider client={queryClient}>
      <IconContext.Provider value={{ weight: "fill" }}>
        <ThemeProvider defaultTheme="dark" storageKey="ui-theme">
          <TooltipProvider delayDuration={200}>
            <BrowserRouter>
              <App />
              <Toaster />
            </BrowserRouter>
          </TooltipProvider>
        </ThemeProvider>
      </IconContext.Provider>
    </QueryClientProvider>
  </StrictMode>,
);
