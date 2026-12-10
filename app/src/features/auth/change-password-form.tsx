import { useState, type FormEvent } from "react";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { useChangePasswordMutation } from "@/features/auth/queries/useAuthQuery";

const MIN_PASSWORD_LENGTH = 10;

export function ChangePasswordForm() {
  const [currentPassword, setCurrentPassword] = useState("");
  const [nextPassword, setNextPassword] = useState("");
  const [confirmPassword, setConfirmPassword] = useState("");
  const [clientError, setClientError] = useState<string | null>(null);
  const changePassword = useChangePasswordMutation();

  const clearErrors = () => {
    if (clientError !== null) {
      setClientError(null);
    }
    if (changePassword.error) {
      changePassword.reset();
    }
  };

  const handleSubmit = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    setClientError(null);

    if (Array.from(nextPassword).length < MIN_PASSWORD_LENGTH) {
      changePassword.reset();
      setClientError(
        `Use at least ${MIN_PASSWORD_LENGTH} characters; a short phrase works well, like "red barn on maple road".`,
      );
      return;
    }

    if (nextPassword !== confirmPassword) {
      changePassword.reset();
      setClientError("The new passwords do not match.");
      return;
    }

    changePassword.mutate(
      { current: currentPassword, next: nextPassword },
      {
        onSuccess: () => {
          setCurrentPassword("");
          setNextPassword("");
          setConfirmPassword("");
          setClientError(null);
          changePassword.reset();
          toast.success(
            "Password updated. Other sessions have been signed out.",
          );
        },
      },
    );
  };

  const errorMessage = clientError ?? changePassword.error?.message ?? null;

  return (
    <Card>
      <CardHeader>
        <CardTitle className="text-lg">Change password</CardTitle>
        <CardDescription>
          Updating your password signs out your other browsers and devices while
          keeping this browser signed in.
        </CardDescription>
      </CardHeader>
      <CardContent>
        <form onSubmit={handleSubmit} className="space-y-4">
          <div className="space-y-2">
            <Label htmlFor="profile-current-password">Current password</Label>
            <Input
              id="profile-current-password"
              type="password"
              autoComplete="current-password"
              value={currentPassword}
              onChange={(e) => {
                clearErrors();
                setCurrentPassword(e.target.value);
              }}
              disabled={changePassword.isPending}
              required
            />
          </div>

          <div className="space-y-2">
            <Label htmlFor="profile-new-password">New password</Label>
            <Input
              id="profile-new-password"
              type="password"
              autoComplete="new-password"
              aria-describedby="profile-new-password-hint"
              value={nextPassword}
              onChange={(e) => {
                clearErrors();
                setNextPassword(e.target.value);
              }}
              disabled={changePassword.isPending}
              required
            />
            <p
              id="profile-new-password-hint"
              className="text-xs text-muted-foreground"
            >
              At least {MIN_PASSWORD_LENGTH} characters. A short phrase works
              well.
            </p>
          </div>

          <div className="space-y-2">
            <Label htmlFor="profile-confirm-password">
              Confirm new password
            </Label>
            <Input
              id="profile-confirm-password"
              type="password"
              autoComplete="new-password"
              value={confirmPassword}
              onChange={(e) => {
                clearErrors();
                setConfirmPassword(e.target.value);
              }}
              disabled={changePassword.isPending}
              required
            />
          </div>

          {errorMessage && (
            <p role="alert" className="text-sm text-destructive">
              {errorMessage}
            </p>
          )}

          <div>
            <Button type="submit" disabled={changePassword.isPending}>
              {changePassword.isPending
                ? "Updating password..."
                : "Change password"}
            </Button>
          </div>
        </form>
      </CardContent>
    </Card>
  );
}
