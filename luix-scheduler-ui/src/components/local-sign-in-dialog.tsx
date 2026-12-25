import { useState, type FormEvent } from "react";
import axios from "axios";
import {
  BaseDialog,
  Dialog,
  Input,
  Label,
  LoadingButton,
} from "@luixtech/ui";
import {
  LockPasswordIcon as LockPasswordBoldDuotone,
} from "@solar-icons/react/bold-duotone";
import { authApi } from "@/lib/api";

interface LocalSignInDialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onSuccess: () => void;
}

export function LocalSignInDialog({
  open,
  onOpenChange,
  onSuccess,
}: LocalSignInDialogProps) {
  const [username, setUsername] = useState("admin");
  const [password, setPassword] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);

  const handleSubmit = async (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    if (!username.trim() || !password) {
      setError("Please enter both username and password.");
      return;
    }

    setError(null);
    setSubmitting(true);
    try {
      await authApi.localLogin({
        username: username.trim(),
        password,
      });
      setPassword("");
      onOpenChange(false);
      onSuccess();
    } catch (err) {
      if (axios.isAxiosError<{ message?: string }>(err)) {
        setError(err.response?.data?.message || "Invalid username or password.");
      } else {
        setError("Invalid username or password.");
      }
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <Dialog
      open={open}
      onOpenChange={(nextOpen) => {
        if (!nextOpen) {
          setError(null);
          setPassword("");
        }
        onOpenChange(nextOpen);
      }}
    >
      <BaseDialog
        size="sm"
        title={
          <span className="inline-flex items-center gap-2">
            <LockPasswordBoldDuotone size={18} className="text-primary" />
            <span>Sign In</span>
          </span>
        }
        description="Enter your standalone administrator credentials to continue."
      >
        <form onSubmit={handleSubmit} className="space-y-4">
          {error && (
            <div className="rounded-xl border border-rose-500/30 bg-rose-500/10 px-3 py-2 text-xs font-medium text-rose-500">
              {error}
            </div>
          )}

          <div className="space-y-1.5">
            <Label
              htmlFor="local-auth-username"
              className="text-xs font-semibold"
            >
              Username
            </Label>
            <Input
              id="local-auth-username"
              name="username"
              autoComplete="username"
              autoFocus
              value={username}
              onChange={(e) => setUsername(e.target.value)}
              placeholder="admin"
              disabled={submitting}
            />
          </div>

          <div className="space-y-1.5">
            <Label
              htmlFor="local-auth-password"
              className="text-xs font-semibold"
            >
              Password
            </Label>
            <Input
              id="local-auth-password"
              name="password"
              type="password"
              autoComplete="current-password"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              placeholder="Enter password"
              disabled={submitting}
            />
          </div>

          <div className="pt-1">
            <LoadingButton
              type="submit"
              loading={submitting}
              className="w-full rounded-xl"
            >
              {submitting ? "Signing in..." : "Sign In"}
            </LoadingButton>
          </div>
        </form>
      </BaseDialog>
    </Dialog>
  );
}
