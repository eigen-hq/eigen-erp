// Single letters as keys, such as / or J and K. Who speaks to the computer or
// hits keys by accident switches them off (WCAG 2.1.4).
const name = "letters";
const kept = () => {
  try {
    return localStorage.getItem(name) !== "off";
  } catch {
    return true;
  }
};
class Letters {
  on = $state(kept());
  set(on: boolean) {
    this.on = on;
    try {
      if (on) localStorage.removeItem(name);
      else localStorage.setItem(name, "off");
    } catch {
      // then it holds until the page is closed
    }
  }
}
export const letters = new Letters();
