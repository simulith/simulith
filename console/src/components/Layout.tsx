import { Outlet } from "react-router-dom";
import { ConsoleShell } from "./ConsoleShell";

export default function Layout() {
  return (
    <ConsoleShell>
      <Outlet />
    </ConsoleShell>
  );
}
