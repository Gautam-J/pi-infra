import { NavLink, Route, Routes, useLocation } from 'react-router'
import { AddGame } from './screens/AddGame'
import { Analyses } from './screens/Analyses'
import { AnalysisScreen } from './screens/Analysis'
import { CoachScreen } from './screens/Coach'
import { DrillScreen } from './screens/Drill'
import { Games } from './screens/Games'
import { InsightsScreen } from './screens/Insights'
import { PictureScreen } from './screens/Picture'
import { Practice } from './screens/Practice'
import { RepertoireScreen } from './screens/Repertoire'
import { Review } from './screens/Review'
import { SetUp } from './screens/SetUp'

const icons = {
  games: 'M4 6h16M4 12h16M4 18h10',
  coach: 'M12 3l9 5-9 5-9-5zM6 10.500V16c0 1.500 2.700 3 6 3s6-1.500 6-3v-5.500',
  insights: 'M4 20V11M10 20V4M16 20v-7M22 20H2',
  lines: 'M5 4h5a2 2 0 0 1 2 2v14a2 2 0 0 0-2-2H5zM19 4h-5a2 2 0 0 0-2 2v14a2 2 0 0 1 2-2h5z',
  analysis: 'M10.500 4a6.500 6.500 0 1 0 0 13 6.500 6.500 0 0 0 0-13zM15.500 15.500L21 21',
  add: 'M12 5v14M5 12h14',
}

function Tab({ to, icon, children }: { to: string; icon: keyof typeof icons; children: string }) {
  return (
    <NavLink to={to} end={to === '/'} className="tab">
      <svg viewBox="0 0 24 24" aria-hidden="true"><path d={icons[icon]} /></svg>
      {children}
    </NavLink>
  )
}

export default function App() {
  const { pathname } = useLocation()
  const full = pathname.startsWith('/games/') || pathname.startsWith('/practice') || pathname.startsWith('/drill') || pathname.startsWith('/analysis/')
  return (
    <div className={full ? 'app full' : 'app'}>
      <main>
        <Routes>
          <Route path="/" element={<Games />} />
          <Route path="/games/:id" element={<Review />} />
          <Route path="/insights" element={<InsightsScreen />} />
          <Route path="/repertoire" element={<RepertoireScreen />} />
          <Route path="/drill" element={<DrillScreen />} />
          <Route path="/coach" element={<CoachScreen />} />
          <Route path="/practice" element={<Practice />} />
          <Route path="/analysis" element={<Analyses />} />
          <Route path="/analysis/setup" element={<SetUp />} />
          <Route path="/analysis/picture" element={<PictureScreen />} />
          <Route path="/analysis/:id" element={<AnalysisScreen />} />
          <Route path="/add" element={<AddGame />} />
          <Route path="*" element={<p className="empty">This page does not exist.</p>} />
        </Routes>
      </main>
      <nav className="tabs" aria-label="Main">
        <Tab to="/" icon="games">Games</Tab>
        <Tab to="/insights" icon="insights">Insights</Tab>
        <Tab to="/coach" icon="coach">Coach</Tab>
        <Tab to="/repertoire" icon="lines">Repertoire</Tab>
        <Tab to="/analysis" icon="analysis">Analysis</Tab>
        <Tab to="/add" icon="add">Add</Tab>
      </nav>
    </div>
  )
}
