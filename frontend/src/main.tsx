import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { BrowserRouter } from 'react-router-dom'
import App from './App'
import { AuthProvider } from './auth'
import { applySavedFontSize, FontSizeProvider } from './fontsize'
import './styles.css'

applySavedFontSize()

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <BrowserRouter>
      <FontSizeProvider>
        <AuthProvider>
          <App />
        </AuthProvider>
      </FontSizeProvider>
    </BrowserRouter>
  </StrictMode>,
)
