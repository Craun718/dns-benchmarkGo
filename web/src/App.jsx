import "./App.css";
import { Toaster } from "sonner";
import Desktop from "./components/Desktop";
import { isDesktop } from "./desktop";
import Analyze from "./components/Analyze";
import NavBar from "./components/NavBar";
import { FileProvider } from "./contexts/FileContext";

const App = () => {
  return (
    <div id="app">
      <FileProvider>
        <Toaster position="top-center" expand={false} richColors />
        {isDesktop ? <Desktop /> : <><NavBar /><Analyze /></>}
      </FileProvider>
    </div>
  );
};

export default App;
