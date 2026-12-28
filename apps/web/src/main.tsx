import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { BrowserRouter, Link, Route, Routes } from "react-router";
import "./index.css";
import { Join } from "./Join";
import { Student } from "./Student";
import { Teach } from "./Teach";
import { ClassPage } from "./ClassPage";
import { Dashboard } from "./Dashboard";
import { TeacherMachine } from "./TeacherMachine";
import { Notice } from "./ui";

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    {import.meta.env.VITE_FAKE === "1" && (
      <p className="fixed right-2 bottom-2 z-10 rounded-lg bg-ink px-2 py-1 text-sm text-canvas">
        Fake data: machines and memory are invented
      </p>
    )}
    <BrowserRouter>
      <Routes>
        <Route path="/" element={<Join />} />
        <Route path="/machine" element={<Student />} />
        <Route path="/teach" element={<Teach />} />
        <Route path="/teach/:classId" element={<ClassPage />}>
          <Route index element={<Dashboard />} />
          <Route path=":machineId" element={<TeacherMachine />} />
        </Route>
        <Route path="*" element={<Notice text="There is no page here."><Link className="underline" to="/">Join a class</Link></Notice>} />
      </Routes>
    </BrowserRouter>
  </StrictMode>,
);
