package app.literay.spike

import androidx.compose.foundation.background
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.Delete
import androidx.compose.material.icons.filled.Language
import androidx.compose.material3.FilledIconButton
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp

private val DomainAllowed = Regex("^[a-z0-9.-]+$")

fun parseSites(text: String): List<String> {
    val result = LinkedHashSet<String>()
    val tokens = text.split(',', ' ', '\t', '\n', '\r')
    for (raw in tokens) {
        var token = raw.trim().lowercase()
        if (token.isEmpty()) continue
        val schemeIdx = token.indexOf("://")
        if (schemeIdx >= 0) token = token.substring(schemeIdx + 3)
        val cutIdx = token.indexOfFirst { it == '/' || it == '?' || it == '#' }
        if (cutIdx >= 0) token = token.substring(0, cutIdx)
        val colonIdx = token.indexOf(':')
        if (colonIdx >= 0) token = token.substring(0, colonIdx)
        if (token.startsWith("www.")) token = token.removePrefix("www.")
        token = token.trim('.')
        if (!token.contains('.')) continue
        if (!DomainAllowed.matches(token)) continue
        result.add(token)
    }
    return result.toList()
}

@Composable
fun SitesScreen(
    sites: List<String>,
    onAdd: (List<String>) -> Unit,
    onRemove: (String) -> Unit,
) {
    var input by remember { mutableStateOf("") }
    var showError by remember { mutableStateOf(false) }
    val haptics = LocalHapticFeedback.current
    val addInteraction = remember { MutableInteractionSource() }

    fun submit() {
        val parsed = parseSites(input)
        if (parsed.isEmpty()) {
            showError = true
            Haptics.reject(haptics)
        } else {
            onAdd(parsed.filter { it !in sites })
            input = ""
            showError = false
            Haptics.confirm(haptics)
        }
    }

    Column(
        modifier = Modifier
            .fillMaxSize()
            .padding(start = 16.dp, end = 16.dp, top = 12.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Text(
            text = "Websites",
            fontSize = 22.sp,
            fontWeight = FontWeight.Medium,
            color = MaterialTheme.colorScheme.onSurface,
        )
        Text(
            text = "These sites and their subdomains skip the VPN and connect directly.",
            fontSize = 12.sp,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.Top,
            horizontalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            OutlinedTextField(
                value = input,
                onValueChange = {
                    input = it
                    showError = false
                },
                modifier = Modifier.weight(1f),
                singleLine = true,
                isError = showError,
                label = { Text("Add a website") },
                placeholder = { Text("example.com") },
                supportingText = if (showError) {
                    { Text("Enter a domain like example.com") }
                } else {
                    null
                },
                keyboardOptions = KeyboardOptions(imeAction = ImeAction.Done),
                keyboardActions = KeyboardActions(onDone = { submit() }),
            )
            FilledIconButton(
                onClick = { submit() },
                modifier = Modifier.pressScale(addInteraction),
                interactionSource = addInteraction,
            ) {
                Icon(
                    imageVector = Icons.Filled.Add,
                    contentDescription = "Add website",
                )
            }
        }

        if (sites.isEmpty()) {
            Box(
                modifier = Modifier.fillMaxSize(),
                contentAlignment = Alignment.Center,
            ) {
                Column(
                    horizontalAlignment = Alignment.CenterHorizontally,
                    verticalArrangement = Arrangement.spacedBy(6.dp),
                    modifier = Modifier.padding(bottom = 48.dp),
                ) {
                    Text(
                        text = "No websites added",
                        style = MaterialTheme.typography.titleMedium,
                        textAlign = TextAlign.Center,
                    )
                    Text(
                        text = "Add banks, local sites or anything that blocks VPNs.",
                        fontSize = 13.sp,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        textAlign = TextAlign.Center,
                    )
                }
            }
        } else {
            LazyColumn(
                modifier = Modifier.fillMaxSize(),
                verticalArrangement = Arrangement.spacedBy(2.dp),
            ) {
                items(sites, key = { it }) { domain ->
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .animateItem()
                            .background(
                                color = MaterialTheme.colorScheme.surfaceContainer,
                                shape = RoundedCornerShape(16.dp),
                            )
                            .padding(horizontal = 16.dp, vertical = 12.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(12.dp),
                    ) {
                        Icon(
                            imageVector = Icons.Filled.Language,
                            contentDescription = null,
                            modifier = Modifier.size(20.dp),
                            tint = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                        Text(
                            text = domain,
                            modifier = Modifier.weight(1f),
                            fontSize = 15.sp,
                            fontWeight = FontWeight.Medium,
                            color = MaterialTheme.colorScheme.onSurface,
                        )
                        IconButton(
                            onClick = {
                                Haptics.tick(haptics)
                                onRemove(domain)
                            },
                        ) {
                            Icon(
                                imageVector = Icons.Filled.Delete,
                                contentDescription = "Remove $domain",
                                tint = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                        }
                    }
                }
            }
        }
    }
}
