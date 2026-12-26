// How prepared steps look, one card for each thing the agent prepares.
import { cards } from "@cell/app";
import { settled } from "../parts/Assumed.svelte";
import Access from "./Access.svelte";
import Account from "./Account.svelte";
import Ask from "./Ask.svelte";
import Choose from "./Choose.svelte";
import Company from "./Company.svelte";
import Doc from "./Doc.svelte";
import Entry from "./Entry.svelte";
import Euros from "./Euros.svelte";
import Expense from "./Expense.svelte";
import Month from "./Month.svelte";
import Payments from "./Payments.svelte";
import Order from "./Order.svelte";
import Reminder from "./Reminder.svelte";
import Reply from "./Reply.svelte";
import Returned from "./Returned.svelte";
import Small from "./Small.svelte";
import Unread from "./Unread.svelte";
import Vat from "./Vat.svelte";

const send = { de: "Senden", en: "Send" }, sent = { de: "Ist unterwegs.", en: "It is on its way." };
const seen = { card: Reply, yes: { de: "Alles klar", en: "All right" }, did: { de: "Ist erledigt.", en: "That is done." } };
cards({
  sendDocument: { card: Doc, yes: send, did: sent, later: true, ready: settled },
  issueDocument: { card: Doc, ready: settled, yes: { de: "Fertigstellen", en: "Finish it" }, did: { de: "Ist fertig.", en: "It is finished." } },
  cancelInvoice: { card: Doc, yes: { de: "Stornieren", en: "Cancel it" }, did: { de: "Ist storniert.", en: "It is cancelled." } },
  writeOff: { card: Doc, yes: { de: "Aufgeben", en: "Give up on it" }, did: { de: "Gut, ich erinnere nicht mehr daran.", en: "All right, no more reminders." } },
  sendReminder: { card: Reminder, yes: { de: "Erinnern", en: "Remind them" }, did: { de: "Die Erinnerung ist raus.", en: "The reminder is out." }, later: true },
  sendFollowUp: { card: Ask, yes: { de: "Nachfragen", en: "Ask them" }, did: { de: "Die Nachfrage ist raus.", en: "The question is out." }, later: true },
  confirmOrder: { card: Order, yes: { de: "Bestätigen", en: "Confirm it" }, did: { de: "Die Bestätigung ist raus.", en: "The confirmation is out." }, later: true },
  expense: { card: Expense, yes: { de: "Stimmt so", en: "That is right" }, did: { de: "Geprüft.", en: "Checked." } },
  acceptExpense: { card: Expense, yes: { de: "Stimmt so", en: "That is right" }, did: { de: "Geprüft.", en: "Checked." } },
  unread: { card: Unread, yes: { de: "Eintragen", en: "Enter it" }, did: { de: "Eingetragen.", en: "Entered." } },
  euros: { card: Euros, yes: { de: "Stimmt so", en: "That is right" }, did: { de: "Eingetragen.", en: "Entered." } },
  acceptAccount: { card: Expense, yes: { de: "Konto stimmt", en: "It is right" }, did: { de: "Geprüft.", en: "Checked." } },
  changeAccount: { card: Account, yes: { de: "Ja, umstellen", en: "Yes, switch" }, did: { de: "Künftig geht das Geld dorthin.", en: "The money goes there from now on." } },
  chooseAccount: { card: Choose, yes: { de: "Dorthin zahlen", en: "Pay there" }, did: { de: "Gut, dorthin geht das Geld.", en: "Good, the money goes there." } },
  preparePayments: { card: Payments, yes: { de: "Vorbereiten", en: "Prepare them" }, did: { de: "Bereit für die Bank.", en: "Ready for the bank." } },
  assignEntry: { card: Entry, yes: { de: "Ja, gehört dazu", en: "Yes, it belongs" }, did: { de: "Zugeordnet.", en: "Matched." } },
  fileVat: { card: Vat, yes: { de: "Ist gemeldet", en: "It is reported" }, did: { de: "Notiert. Kommt noch etwas dazu, sage ich Bescheid.", en: "Noted. If something else comes in, I tell you." } },
  leaveSmallBusiness: { card: Small, yes: { de: "Ja, umstellen", en: "Yes, change it" }, did: { de: "Gut, ab dann rechne ich die Steuer dazu.", en: "Good, I add the tax from then on." } },
  rhythm: { card: Company, yes: { de: "Ja, umstellen", en: "Yes, change it" }, did: { de: "Gut, so melden wir ab jetzt.", en: "Good, that is how we report from now on." } },
  handOverMonth: { card: Month, yes: { de: "Übergeben", en: "Hand it over" }, did: { de: "Der Monat ist übergeben.", en: "The month is handed over." }, later: true },
  alone: { card: Company, yes: { de: "Ja, mach das", en: "Yes, do that" }, did: { de: "Gut, das nehme ich dir ab.", en: "Good, I will take care of that." } },
  accepted: seen,
  declined: seen,
  withdrawn: seen,
  question: { card: Reply, yes: send, did: { de: "Die Antwort ist unterwegs.", en: "The answer is on its way." }, later: true },
  answerQuestion: { card: Reply, yes: send, did: { de: "Die Antwort ist unterwegs.", en: "The answer is on its way." }, later: true },
  saidYes: { card: Reply, yes: { de: "Zusage notieren", en: "Note their yes" }, did: { de: "Glückwunsch! Der Auftrag gehört euch.", en: "Congratulations! The job is yours." } },
  saidNo: { card: Reply, yes: { de: "Absage notieren", en: "Note their no" }, did: { de: "Schade. Notiert.", en: "A pity. Noted." } },
  pays: { card: Reply, yes: { de: "So lange warten", en: "Wait until then" }, did: { de: "Gut, ich warte noch.", en: "All right, I will wait." } },
  sendAgain: { card: Returned, yes: { de: "Erneut senden", en: "Send again" }, did: sent, later: true },
  access: { card: Access, yes: { de: "Ansehen lassen", en: "Let them look" }, did: { de: "Gut, dort sind die Bücher jetzt zu sehen.", en: "Good, they can see the books now." } },
  setAccess: { card: Access, yes: { de: "Ja, so festlegen", en: "Yes, set it so" }, did: { de: "Ist festgelegt.", en: "It is set." } },
  confirmCompany: { card: Company, yes: { de: "Ja, so ändern", en: "Yes, change it" }, did: { de: "Ist geändert.", en: "It is changed." } },
});
