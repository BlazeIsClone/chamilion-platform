import { Navigate, createFileRoute } from '@tanstack/react-router'
import { useQuery } from '@tanstack/react-query'
import { api, call, ws } from '@/api/client'
import { ErrorNote, Loading } from '@/components/common'
import { InvoiceEditor } from '@/components/invoice-editor'
import { keys, useWorkspace } from '@/lib/workspace'

export const Route = createFileRoute('/_app/invoices/$invoiceId/edit')({ component: EditInvoice })

function EditInvoice() {
  const w = useWorkspace()
  const { invoiceId } = Route.useParams()
  const inv = useQuery({
    queryKey: keys.invoice(w.id, invoiceId),
    queryFn: () => call(api.GET('/v1/invoices/{invoiceId}', { params: { header: ws(w.id), path: { invoiceId } } })),
  })
  if (inv.isPending) return <Loading />
  if (inv.isError) return <ErrorNote error={inv.error} />
  if (inv.data.status !== 'draft') return <Navigate to="/invoices/$invoiceId" params={{ invoiceId }} />
  return <InvoiceEditor invoice={inv.data} />
}
