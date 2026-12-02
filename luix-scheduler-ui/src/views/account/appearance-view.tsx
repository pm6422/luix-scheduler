import { useNavigate } from "react-router-dom";
import { PageHeader, ThemeAppearancePicker } from "@luixtech/ui";

export function AccountAppearanceView() {
  const navigate = useNavigate();

  return (
    <div className="space-y-6">
      <PageHeader
        title="Appearance"
        description="Customize the appearance of the application."
        onBack={() => navigate("/account")}
        backMobileOnly
        showSeparator
      />
      <ThemeAppearancePicker />
    </div>
  );
}
