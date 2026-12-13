import { createFileRoute } from '@tanstack/react-router'
import { InvoiceEditor } from '@/components/invoice-editor'

export const Route = createFileRoute('/_app/invoices/new')({ component: () => <InvoiceEditor /> })
