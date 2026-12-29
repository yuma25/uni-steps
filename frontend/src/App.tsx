import { BrowserRouter, Navigate, Route, Routes } from 'react-router-dom';
import { AuthProvider } from './hooks/useAuth';
import { LoginPage } from './pages/LoginPage';
import { AuthCompletePage } from './pages/AuthCompletePage';
import { SelectGroupPage } from './pages/SelectGroupPage';
import { DashboardPage } from './pages/DashboardPage';

export default function App() {
  return (
    <AuthProvider>
      <BrowserRouter>
        <Routes>
          <Route path="/login" element={<LoginPage />} />
          <Route path="/auth/complete" element={<AuthCompletePage />} />
          <Route path="/select-group" element={<SelectGroupPage />} />
          <Route path="/dashboard" element={<DashboardPage />} />
          <Route path="*" element={<Navigate to="/select-group" replace />} />
        </Routes>
      </BrowserRouter>
    </AuthProvider>
  );
}
