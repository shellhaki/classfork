import { lazy, StrictMode, Suspense } from "react";
import { createRoot } from "react-dom/client";
import { BrowserRouter, Link, Route, Routes } from "react-router";
import "./index.css";
import { Join } from "./Join";
import { Teach } from "./Teach";
import { ClassPage } from "./ClassPage";
import { Dashboard } from "./Dashboard";
import { Notice } from "./ui";

// The front page does not need the terminal, and the app does not need the front page.
const Landing = lazy(() => import("./Landing").then((m) => ({ default: m.Landing })));
const Student = lazy(() => import("./Student").then((m) => ({ default: m.Student })));
const TeacherMachine = lazy(() => import("./TeacherMachine").then((m) => ({ default: m.TeacherMachine })));

// Links with only a code, which teachers shared before the front page existed.
if (location.pathname === "/" && new URLSearchParams(location.search).has("code"))
  history.replaceState(null, "", `/join${location.search}`);

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    {import.meta.env.VITE_FAKE === "1" && (
      <p className="fixed right-2 bottom-2 z-10 rounded-lg bg-ink px-2 py-1 text-sm text-white">
        Fake data: machines and memory are invented
      </p>
    )}
    <BrowserRouter>
      <Suspense>
      <Routes>
        <Route path="/" element={<Landing />} />
        <Route path="/join" element={<Join />} />
        <Route path="/machine" element={<Student />} />
        <Route path="/teach" element={<Teach />} />
        <Route path="/teach/:classId" element={<ClassPage />}>
          <Route index element={<Dashboard />} />
          <Route path=":machineId" element={<TeacherMachine />} />
        </Route>
        <Route path="*" element={<Notice text="There is no page here."><Link className="underline" to="/">Classfork</Link></Notice>} />
      </Routes>
      </Suspense>
    </BrowserRouter>
  </StrictMode>,
);
