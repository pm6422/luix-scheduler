import { useNavigate } from "react-router-dom";
import { BackButton, Separator, ThemeAppearancePicker } from "@luixtech/ui";

export function AccountAppearanceView() {
  const navigate = useNavigate();

  return (
    <div className="space-y-6">
      <div className="flex items-center justify-between gap-4">
        <div className="space-y-1">
          <h2 className="text-xl sm:text-2xl font-black tracking-tight text-foreground">
            Appearance
          </h2>
          <p className="text-xs md:text-sm text-muted-foreground">
            Customize the appearance of the application.
          </p>
        </div>
        <BackButton
          variant="icon"
          onClick={() => navigate("/account")}
          className="md:hidden shrink-0"
        />
      </div>
      <Separator />
      <ThemeAppearancePicker />
    </div>
  );
}
