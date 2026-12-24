// How prepared steps look, one card for each thing the agent prepares.
import { cards } from "@cell/app";
import Alone from "./Alone.svelte";
import Doc from "./Doc.svelte";
import Entry from "./Entry.svelte";
import Expense from "./Expense.svelte";
import Month from "./Month.svelte";
import Payments from "./Payments.svelte";
import Reminder from "./Reminder.svelte";
import Unread from "./Unread.svelte";

const send = { de: "Senden", en: "Send" }, sent = { de: "Ist unterwegs.", en: "It is on its way." };
cards({
  sendDocument: { card: Doc, yes: send, did: sent },
  issueDocument: { card: Doc, yes: { de: "Fertigstellen", en: "Finish it" }, did: { de: "Ist fertig.", en: "It is finished." } },
  cancelInvoice: { card: Doc, yes: { de: "Stornieren", en: "Cancel it" }, did: { de: "Ist storniert.", en: "It is cancelled." } },
  writeOff: { card: Doc, yes: { de: "Aufgeben", en: "Give up on it" }, did: { de: "Gut, ich erinnere nicht mehr daran.", en: "All right, no more reminders." } },
  sendReminder: { card: Reminder, yes: { de: "Erinnern", en: "Remind them" }, did: { de: "Die Erinnerung ist raus.", en: "The reminder is out." } },
  expense: { card: Expense, yes: { de: "Stimmt so", en: "That is right" }, did: { de: "Geprüft.", en: "Checked." } },
  acceptExpense: { card: Expense, yes: { de: "Stimmt so", en: "That is right" }, did: { de: "Geprüft.", en: "Checked." } },
  unread: { card: Unread, yes: { de: "Eintragen", en: "Enter it" }, did: { de: "Eingetragen.", en: "Entered." } },
  preparePayments: { card: Payments, yes: { de: "Vorbereiten", en: "Prepare them" }, did: { de: "Bereit für die Bank.", en: "Ready for the bank." } },
  assignEntry: { card: Entry, yes: { de: "Ja, gehört dazu", en: "Yes, it belongs" }, did: { de: "Zugeordnet.", en: "Matched." } },
  handOverMonth: { card: Month, yes: { de: "Übergeben", en: "Hand it over" }, did: { de: "Der Monat ist übergeben.", en: "The month is handed over." } },
  updateCompany: { card: Alone, yes: { de: "Ja, mach das", en: "Yes, do that" }, did: { de: "Gut, das nehme ich dir ab.", en: "Good, I will take care of that." } },
});
