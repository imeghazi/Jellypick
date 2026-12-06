import { BrowserRouter, Link, Route, Routes } from "react-router";

import { Navbar } from "./components/Navbar";
import { I18nProvider } from "./i18n";
import { Admin } from "./pages/Admin";
import { Dashboard } from "./pages/Dashboard";
import { Home } from "./pages/Home";
import { Join } from "./pages/Join";
import { JoinParty } from "./pages/JoinParty";
import { LocalLogin } from "./pages/LocalLogin";
import { Login } from "./pages/Login";
import { NotFound } from "./pages/NotFound";
import { PartyDetail } from "./pages/PartyDetail";
import { Search } from "./pages/Search";
import { Settings } from "./pages/Settings";
import { NotifyProvider } from "./state/notify";
import { SessionProvider } from "./state/session";
import { ThemeProvider } from "./state/theme";

/** The application shell: the providers, the top bar and the routed pages. */
export function App() {
  return (
    <I18nProvider>
      <ThemeProvider>
        <NotifyProvider>
          <SessionProvider>
            <BrowserRouter>
              <div className="flex min-h-screen flex-col">
                <Navbar />
                <main className="flex-1">
                  <Routes>
                    <Route path="/" element={<Home />} />
                    <Route path="/login" element={<Login />} />
                    <Route path="/login/local" element={<LocalLogin />} />
                    <Route path="/join" element={<Join />} />
                    <Route path="/parties/:id/join" element={<JoinParty />} />
                    <Route path="/parties/:id" element={<PartyDetail />} />
                    <Route path="/dashboard" element={<Dashboard />} />
                    <Route path="/search" element={<Search />} />
                    <Route path="/settings" element={<Settings />} />
                    <Route path="/admin" element={<Admin />} />
                    <Route path="*" element={<NotFound />} />
                  </Routes>
                </main>
                <footer className="border-t border-card-border px-4 py-6 text-center text-xs text-slate-400">
                  <Link to="/" className="font-bold gradient-text">
                    Jellypick
                  </Link>
                </footer>
              </div>
            </BrowserRouter>
          </SessionProvider>
        </NotifyProvider>
      </ThemeProvider>
    </I18nProvider>
  );
}