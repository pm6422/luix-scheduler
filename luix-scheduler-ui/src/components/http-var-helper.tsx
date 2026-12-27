import { useMemo } from "react";
import { copyText } from "@luixtech/ui";
import { Link } from "react-router-dom";
import {
  LockKeyholeIcon as LockKeyholeBoldDuotone,
} from "@solar-icons/react/bold-duotone";
import { toast } from "sonner";
import type { VariableView } from "@/lib/api";

const TEMPLATE_VAR_REGEX = /\{\{([A-Z_][A-Z0-9_]*)\}\}/g;

interface HttpVarHelperProps {
  variables: VariableView[];
  texts: string[];
  isAdmin: boolean;
}

export function HttpVarHelper({
  variables,
  texts,
  isAdmin,
}: HttpVarHelperProps) {
  const unknownVars = useMemo(() => {
    if (!isAdmin) return [];
    const known = new Set(variables.map((v) => v.name));
    const missing = new Set<string>();
    const re = new RegExp(TEMPLATE_VAR_REGEX.source, "g");
    for (const text of texts) {
      if (!text) continue;
      let match: RegExpExecArray | null;
      while ((match = re.exec(text)) !== null) {
        const name = match[1];
        if (!known.has(name)) {
          missing.add(name);
        }
      }
      re.lastIndex = 0;
    }
    return Array.from(missing).sort();
  }, [variables, texts, isAdmin]);

  const handleCopy = async (name: string) => {
    const token = `{{${name}}}`;
    if (await copyText(token)) {
      toast.success(`Copied ${token}`);
    } else {
      toast.info(token);
    }
  };

  return (
    <div className="space-y-2">
      <div className="flex items-center justify-between gap-2 flex-wrap">
        <span className="ml-0.5 text-xs font-bold text-foreground/90">
          Template Variables
        </span>
        {isAdmin && (
          <Link
            to="/settings/variables"
            target="_blank"
            className="text-xs text-foreground/80 hover:underline"
          >
            + Manage Variables
          </Link>
        )}
      </div>

      {unknownVars.length > 0 && (
        <div className="rounded-lg border border-amber-500/25 bg-amber-500/10 px-2.5 py-1.5 text-xs text-amber-700 dark:text-amber-300">
          Unknown variable{unknownVars.length > 1 ? "s" : ""}:{" "}
          <code className="font-sans font-semibold">
            {unknownVars.map((n) => `{{${n}}}`).join(", ")}
          </code>
        </div>
      )}

      {variables.length > 0 && (
        <div className="flex flex-wrap items-center gap-1.5">
          {variables.map((v) => (
            <button
              key={v.id}
              type="button"
              onClick={() => void handleCopy(v.name)}
              title={`Click to copy {{${v.name}}}`}
              className="inline-flex items-center gap-1 rounded-md border border-border/70 px-2 py-0.5 font-sans text-xs text-foreground hover:bg-accent hover:text-accent-foreground transition-colors"
            >
              {v.isSecret && (
                <span className="text-amber-500 inline-flex shrink-0">
                  <LockKeyholeBoldDuotone size={10} />
                </span>
              )}
              <span>{`{{${v.name}}}`}</span>
            </button>
          ))}
        </div>
      )}

      <p className="text-xs text-muted-foreground leading-relaxed">
        Use <code className="font-sans">{"{{VAR_NAME}}"}</code> in Target URL,
        Headers, or Request Body. Secret values are redacted from logs and
        alerts.
      </p>
    </div>
  );
}
